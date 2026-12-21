"use client";

import { useState } from "react";
import { motion } from "framer-motion";

export interface TimeseriesPoint {
  bucket: string;
  value: number;
}

interface TimeseriesChartProps {
  data: TimeseriesPoint[];
  metric: string;
  height?: number;
}

function formatValue(metric: string, val: number): string {
  if (metric === "cost_usd") return `$${val.toFixed(4)}`;
  if (metric === "error_rate") return `${(val * 100).toFixed(1)}%`;
  if (metric === "latency_p95") return `${Math.round(val)} ms`;
  return Math.round(val).toLocaleString();
}

function formatBucket(bucket: string): string {
  if (!bucket) return "";
  const d = new Date(bucket);
  if (Number.isNaN(d.getTime())) return bucket;
  return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export function TimeseriesChart({
  data,
  metric,
  height = 250,
}: TimeseriesChartProps) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  if (!data || data.length === 0) {
    return (
      <div
        style={{ height }}
        className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-white/10 bg-[#05080f]/80 px-6 text-center"
      >
        <div className="h-2.5 w-2.5 rounded-full bg-emerald-400/60 animate-ping" />
        <div className="text-xs font-medium text-slate-300">
          Waiting for ClickHouse telemetry
        </div>
        <div className="max-w-xs text-[11px] text-slate-500">
          Send requests through ModelGate (:8080) with ClickHouse running to
          stream live timeseries charts here.
        </div>
      </div>
    );
  }

  const width = 820;
  const padX = 48;
  const padY = 26;
  const innerW = width - padX * 2;
  const innerH = height - padY * 2;

  const values = data.map((d) => d.value);
  const maxVal = Math.max(...values, 1e-6);

  const points = data.map((d, i) => {
    const x =
      data.length === 1
        ? padX + innerW / 2
        : padX + (i / (data.length - 1)) * innerW;
    const y = padY + innerH - (d.value / maxVal) * innerH;
    return { x, y, ...d };
  });

  const linePath = points
    .map((p, i) => `${i === 0 ? "M" : "L"} ${p.x.toFixed(1)} ${p.y.toFixed(1)}`)
    .join(" ");

  const areaPath =
    points.length > 0
      ? `${linePath} L ${points[points.length - 1].x.toFixed(1)} ${(
          padY + innerH
        ).toFixed(1)} L ${points[0].x.toFixed(1)} ${(padY + innerH).toFixed(1)} Z`
      : "";

  const hovered = hoverIdx !== null ? points[hoverIdx] : null;

  return (
    <div className="relative w-full select-none">
      <svg
        viewBox={`0 0 ${width} ${height}`}
        className="h-auto w-full overflow-visible"
      >
        <defs>
          <linearGradient id="mgAreaGrad" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#34d399" stopOpacity="0.38" />
            <stop offset="60%" stopColor="#22d3ee" stopOpacity="0.08" />
            <stop offset="100%" stopColor="#22d3ee" stopOpacity="0.0" />
          </linearGradient>
          <linearGradient id="mgLineGrad" x1="0" y1="0" x2="1" y2="0">
            <stop offset="0%" stopColor="#34d399" />
            <stop offset="50%" stopColor="#2dd4bf" />
            <stop offset="100%" stopColor="#38bdf8" />
          </linearGradient>
          <filter id="mgGlow" x="-20%" y="-20%" width="140%" height="140%">
            <feGaussianBlur stdDeviation="3" result="blur" />
            <feMerge>
              <feMergeNode in="blur" />
              <feMergeNode in="SourceGraphic" />
            </feMerge>
          </filter>
        </defs>

        {/* Horizontal grid lines */}
        {[0, 0.25, 0.5, 0.75, 1].map((t) => {
          const y = padY + innerH * (1 - t);
          const labelVal = maxVal * t;
          return (
            <g key={t}>
              <line
                x1={padX}
                y1={y}
                x2={width - padX}
                y2={y}
                stroke="rgba(255,255,255,0.06)"
                strokeDasharray="3 5"
              />
              <text
                x={padX - 10}
                y={y + 3}
                textAnchor="end"
                className="fill-slate-500 font-mono text-[10px]"
              >
                {metric === "cost_usd"
                  ? `$${labelVal.toFixed(3)}`
                  : metric === "error_rate"
                    ? `${(labelVal * 100).toFixed(0)}%`
                    : Math.round(labelVal)}
              </text>
            </g>
          );
        })}

        {/* Vertical hover crosshair */}
        {hovered && (
          <line
            x1={hovered.x}
            y1={padY}
            x2={hovered.x}
            y2={padY + innerH}
            stroke="rgba(52, 211, 153, 0.35)"
            strokeDasharray="3 3"
          />
        )}

        {/* Area & Glowing Line */}
        {areaPath && <path d={areaPath} fill="url(#mgAreaGrad)" />}
        {linePath && (
          <motion.path
            initial={{ pathLength: 0 }}
            animate={{ pathLength: 1 }}
            transition={{ duration: 0.75, ease: "easeOut" }}
            d={linePath}
            fill="none"
            stroke="url(#mgLineGrad)"
            strokeWidth="2.75"
            strokeLinecap="round"
            strokeLinejoin="round"
            filter="url(#mgGlow)"
          />
        )}

        {/* Interactive points */}
        {points.map((p, i) => (
          <g key={p.bucket + i}>
            {hoverIdx === i && (
              <circle
                cx={p.x}
                cy={p.y}
                r={10}
                className="fill-emerald-400/20"
              />
            )}
            <circle
              cx={p.x}
              cy={p.y}
              r={hoverIdx === i ? 5 : 2.5}
              className={
                hoverIdx === i
                  ? "fill-cyan-300 stroke-[#05070b] stroke-2"
                  : "fill-emerald-400/80"
              }
            />
            <rect
              x={p.x - 16}
              y={padY}
              width={32}
              height={innerH}
              fill="transparent"
              className="cursor-crosshair"
              onMouseEnter={() => setHoverIdx(i)}
              onMouseLeave={() => setHoverIdx(null)}
            />
          </g>
        ))}

        {/* X-axis edge labels */}
        <text
          x={padX}
          y={height - 4}
          textAnchor="start"
          className="fill-slate-500 font-mono text-[10px]"
        >
          {formatBucket(points[0].bucket)}
        </text>
        <text
          x={width - padX}
          y={height - 4}
          textAnchor="end"
          className="fill-slate-500 font-mono text-[10px]"
        >
          {formatBucket(points[points.length - 1].bucket)}
        </text>
      </svg>

      {hovered && (
        <div
          style={{
            left: `${Math.min(Math.max((hovered.x / width) * 100, 10), 85)}%`,
          }}
          className="pointer-events-none absolute top-2 -translate-x-1/2 rounded-xl border border-emerald-400/30 bg-[#05080f]/95 px-3.5 py-2 font-mono text-xs shadow-2xl backdrop-blur-md"
        >
          <div className="text-[10px] text-slate-400">
            {formatBucket(hovered.bucket)}
          </div>
          <div className="mt-0.5 text-sm font-bold text-emerald-300">
            {formatValue(metric, hovered.value)}
          </div>
        </div>
      )}
    </div>
  );
}
