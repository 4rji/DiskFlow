#!/bin/sh
set -eu

cd "$(dirname "$0")"
system=$(uname -s)
build_dir="$PWD/cmd/desktop/build/bin"

printf '\n◆  Disk Flow · Reconstruir la app\n\n'
case "$system" in
    Darwin)
        printf '%s\n' '1) Universal (Apple Silicon e Intel)' '2) Apple Silicon (ARM64)' '3) Intel (AMD64)'
        default=1
        app="$build_dir/Disk Flow.app"
        ;;
    Linux)
        printf '%s\n' '1) Linux AMD64' '2) Linux ARM64'
        case "$(uname -m)" in
            aarch64|arm64) default=2 ;;
            x86_64|amd64) default=1 ;;
            *) echo 'Arquitectura de Linux no compatible.' >&2; exit 1 ;;
        esac
        app="$build_dir/Disk Flow"
        ;;
    *) echo 'Disk Flow se compila en macOS o Linux.' >&2; exit 1 ;;
esac

printf '0) Salir\n\n'
while :; do
    printf '¿Qué versión quieres compilar? [%s] ' "$default"
    IFS= read -r choice || choice=''
    case "$system/${choice:-$default}" in
        */0) exit 0 ;;
        Darwin/1) target=darwin/universal ;;
        Darwin/2) target=darwin/arm64 ;;
        Darwin/3) target=darwin/amd64 ;;
        Linux/1) target=linux/amd64 ;;
        Linux/2) target=linux/arm64 ;;
        *) echo 'Elige uno de los números del menú.'; continue ;;
    esac
    break
done

make desktop "WAILS_FLAGS=-platform $target"
printf '\n✓  Disk Flow (%s)\n   %s\n\n' "$target" "$app"
while :; do
    printf '¿Quieres abrir Disk Flow ahora? [s/N] '
    IFS= read -r answer || answer=''
    case "$answer" in
        [sS]|[sS][iIíÍ])
            case "$system" in
                Darwin) exec open -n "$app" ;;
                Linux) exec "$app" ;;
            esac ;;
        ''|[nN]|[nN][oO]) exit 0 ;;
        *) echo 'Responde s o n.' ;;
    esac
done
