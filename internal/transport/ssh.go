package transport

import (
	"bytes"
	"context"
	"diskflow/internal/connections"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	pinned "github.com/skeema/knownhosts"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Prefer key types already enrolled for this host (including hashed entries).
// The regular known_hosts verifier still checks the actual negotiated key.
func hostVerification(file, addr string) (ssh.HostKeyCallback, []string, error) {
	verify, err := knownhosts.New(connections.HomePath(file))
	if err != nil {
		return nil, nil, fmt.Errorf("known_hosts: %w", err)
	}
	var algorithms []string
	trusted := pinned.HostKeyAlgorithms(verify, addr)
	if len(trusted) > 0 {
		allowed := ssh.SupportedAlgorithms().HostKeys
		// Preserve the certificate preference for hosts enrolled through a CA.
		var others []string
		for _, algo := range allowed {
			if strings.Contains(algo, "-cert-") || slices.Contains(trusted, algo) {
				algorithms = append(algorithms, algo)
			} else {
				others = append(others, algo)
			}
		}
		algorithms = append(algorithms, others...)
	}
	check := func(host string, remote net.Addr, key ssh.PublicKey) error {
		err := verify(host, remote, key)
		var mismatch *knownhosts.KeyError
		if !errors.As(err, &mismatch) {
			return err
		}
		presented := fmt.Sprintf("%s %s", key.Type(), ssh.FingerprintSHA256(key))
		if len(mismatch.Want) == 0 {
			return fmt.Errorf("%w. %s presentó %s. Verifica la huella en la consola del servidor antes de registrarla en %s", err, host, presented, file)
		}
		var saved []string
		for _, entry := range mismatch.Want {
			saved = append(saved, fmt.Sprintf("%s %s (%s, línea %d)", entry.Key.Type(), ssh.FingerprintSHA256(entry.Key), entry.Filename, entry.Line))
		}
		return fmt.Errorf("%w. %s presentó %s. Claves guardadas: %s. Comprueba la huella en la consola del servidor antes de cambiar known_hosts", err, host, presented, strings.Join(saved, ", "))
	}
	return check, algorithms, nil
}

func privateSigner(file, secret string, agentKeys []ssh.Signer) (signer ssh.Signer, usedPassphrase bool, err error) {
	path := connections.HomePath(file)
	info, err := os.Stat(path)
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("choose a regular private key file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	signer, err = ssh.ParsePrivateKey(data)
	var encrypted *ssh.PassphraseMissingError
	if !errors.As(err, &encrypted) {
		return signer, false, err
	}
	if secret != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(data, []byte(secret))
		if err == nil {
			return signer, true, nil
		}
	}
	if encrypted.PublicKey != nil {
		for _, k := range agentKeys {
			if bytes.Equal(k.PublicKey().Marshal(), encrypted.PublicKey.Marshal()) {
				return k, false, nil
			}
		}
	}
	if secret == "" {
		return nil, false, fmt.Errorf("unlock the private key in your SSH agent or save its passphrase in the profile: %w", err)
	}
	return nil, false, err
}

func SSH(ctx context.Context, u *url.URL, p connections.Profile) (*ssh.Client, error) {
	kh := p.KnownHosts
	if kh == "" {
		kh = "~/.ssh/known_hosts"
	}
	addr := address(u, "22")
	check, algorithms, err := hostVerification(kh, addr)
	if err != nil {
		return nil, err
	}
	password, err := p.Secret()
	if err != nil {
		return nil, err
	}
	var agentKeys []ssh.Signer
	if socket := os.Getenv("SSH_AUTH_SOCK"); socket != "" {
		if a, err := net.DialTimeout("unix", socket, 3*time.Second); err == nil {
			defer a.Close()
			a.SetDeadline(time.Now().Add(time.Minute))
			agentKeys, _ = agent.NewClient(a).Signers()
		}
	}
	keyFile := p.KeyFile
	if keyFile == "" {
		keyFile = connections.DefaultSSHKey()
	}
	signers := agentKeys
	if keyFile != "" && keyFile != "none" {
		key, usedPassphrase, err := privateSigner(keyFile, password, agentKeys)
		if err != nil && (p.KeyFile != "" || (len(agentKeys) == 0 && password == "")) {
			return nil, fmt.Errorf("SSH private key %s: %w", keyFile, err)
		}
		if key != nil {
			signers = []ssh.Signer{key}
			for _, k := range agentKeys {
				if !bytes.Equal(k.PublicKey().Marshal(), key.PublicKey().Marshal()) {
					signers = append(signers, k)
				}
			}
		}
		if usedPassphrase {
			password = ""
		}
	}
	var methods []ssh.AuthMethod
	if len(signers) > 0 {
		methods = append(methods, ssh.PublicKeys(signers...))
	}
	if password != "" {
		methods = append(methods, ssh.Password(password))
	}
	user := u.User.Username()
	if user == "" {
		user = os.Getenv("USER")
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	raw, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	conn, ch, req, err := ssh.NewClientConn(idleConn{raw}, addr, &ssh.ClientConfig{
		User: user, Auth: methods, HostKeyCallback: check, HostKeyAlgorithms: algorithms,
	})
	if err != nil {
		raw.Close()
		return nil, err
	}
	return ssh.NewClient(conn, ch, req), nil
}
