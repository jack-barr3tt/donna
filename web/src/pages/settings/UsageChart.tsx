import { BarChart } from "echarts/charts";
import {
  GridComponent,
  LegendComponent,
  TooltipComponent,
} from "echarts/components";
import * as echarts from "echarts/core";
import { CanvasRenderer } from "echarts/renderers";
import { useEffect, useRef } from "react";

echarts.use([BarChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer]);

const palette = ["#1c1915", "#5c5348", "#8a7d6b", "#b7aa98", "#3f4a3c", "#6b5344", "#2f3d4a", "#7a4e3a"];

export type UsageChartPoint = {
  start: string;
  group: string;
  value: number;
};

type UsageChartProps = {
  series: UsageChartPoint[];
  bucket: "hour" | "day";
  valueName: string;
  ariaLabel: string;
};

function groupLabel(group: string): string {
  return group.replaceAll("_", " ");
}

function bucketLabel(start: string, bucket: "hour" | "day"): string {
  const date = new Date(start);
  if (bucket === "hour") {
    return date.toLocaleString(undefined, {
      month: "short",
      day: "numeric",
      hour: "numeric",
    });
  }

  return date.toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
  });
}

export function UsageChart({ series, bucket, valueName, ariaLabel }: UsageChartProps) {
  const host = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = host.current;
    if (!el) {
      return;
    }

    const chart = echarts.init(el);
    const starts = [...new Set(series.map((point) => point.start))];
    const groups = [...new Set(series.map((point) => point.group))];
    const values = new Map(series.map((point) => [`${point.start}\0${point.group}`, point.value]));

    chart.setOption({
      color: palette,
      backgroundColor: "transparent",
      textStyle: { color: "#1c1915", fontFamily: "Iowan Old Style, Palatino Linotype, Palatino, serif" },
      tooltip: { trigger: "axis" },
      legend: { top: 0, textStyle: { color: "#1c1915" } },
      grid: { left: 48, right: 16, top: 48, bottom: 32 },
      xAxis: {
        type: "category",
        data: starts.map((start) => bucketLabel(start, bucket)),
        axisLine: { lineStyle: { color: "#c4bbae" } },
        axisLabel: { color: "#5c5348" },
      },
      yAxis: {
        type: "value",
        name: valueName,
        minInterval: 1,
        axisLine: { lineStyle: { color: "#c4bbae" } },
        splitLine: { lineStyle: { color: "#e6dfd2" } },
        axisLabel: { color: "#5c5348" },
      },
      series: groups.map((group) => ({
        name: groupLabel(group),
        type: "bar",
        stack: valueName,
        emphasis: { focus: "series" },
        data: starts.map((start) => values.get(`${start}\0${group}`) ?? 0),
      })),
    });

    const resize = () => {
      chart.resize();
    };
    const observer = new ResizeObserver(resize);
    observer.observe(el);
    window.addEventListener("resize", resize);

    return () => {
      observer.disconnect();
      window.removeEventListener("resize", resize);
      chart.dispose();
    };
  }, [series, bucket, valueName]);

  return <div ref={host} className="h-80 w-full" role="img" aria-label={ariaLabel} />;
}
