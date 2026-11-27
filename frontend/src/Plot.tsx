import { useEffect, useRef } from "react";
import * as echarts from "echarts/core";
import { LineChart } from "echarts/charts";
import {
  GridComponent,
  TooltipComponent,
  LegendComponent,
} from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import { Activity } from "lucide-react";
import type { Sample } from "./model";
echarts.use([
  LineChart,
  GridComponent,
  TooltipComponent,
  LegendComponent,
  CanvasRenderer,
]);
export type Line = {
  name: string;
  color: string;
  key: keyof Sample;
  samples: Sample[];
};
export function Plot({
  lines,
  unit,
  group,
}: {
  lines: Line[];
  unit: string;
  group?: string;
}) {
  const node = useRef<HTMLDivElement>(null);
  const instance = useRef<echarts.EChartsType | null>(null);
  useEffect(() => {
    if (!node.current) return;
    const c = echarts.init(node.current);
    instance.current = c;
    if (group) {
      c.group = group;
      echarts.connect(group);
    }
    const ob = new ResizeObserver(() => c.resize());
    ob.observe(node.current);
    return () => {
      ob.disconnect();
      c.dispose();
      instance.current = null;
    };
  }, [group]);
  useEffect(() => {
    instance.current?.setOption(
      {
        animation: false,
        grid: { left: 49, right: 18, top: 20, bottom: 27 },
        tooltip: {
          trigger: "axis",
          backgroundColor: "#1b222a",
          borderColor: "#39414b",
          textStyle: { color: "#edf4ef" },
        },
        xAxis: {
          type: "value",
          min: 0,
          axisLabel: { color: "#89949c", formatter: "{value}s" },
          splitLine: { show: false },
          axisLine: { lineStyle: { color: "#39414a" } },
        },
        yAxis: {
          type: "value",
          axisLabel: { color: "#89949c", fontSize: 10 },
          splitLine: { lineStyle: { color: "#293039", type: "dashed" } },
        },
        series: lines.map((l) => ({
          name: l.name,
          type: "line",
          showSymbol: l.samples.length < 3,
          symbolSize: 5,
          smooth: false,
          lineStyle: { width: 2 },
          itemStyle: { color: l.color },
          areaStyle: { opacity: 0.055 },
          data: l.samples.map((s) => [+s.Seconds.toFixed(4), s[l.key]]),
        })),
      },
      true,
    );
  }, [lines]);
  const empty = !lines.some((l) => l.samples.some((s) => s[l.key] != null));
  return (
    <div className="plot">
      <div className="legend">
        <span>{unit}</span>
        {lines.map((l) => (
          <b key={l.name}>
            <i style={{ background: l.color }} />
            {l.name}
          </b>
        ))}
      </div>
      <div className="plotbox">
        <div ref={node} className="canvas" />
        {empty && (
          <div className="chartempty">
            <Activity size={18} /> No measurements yet
          </div>
        )}
      </div>
    </div>
  );
}
