"use client";

import { useCallback, useEffect, useState, FormEvent } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { motion, AnimatePresence } from "framer-motion";
import {
  Activity,
  AlertTriangle,
  ArrowUpRight,
  Check,
  Copy,
  Cpu,
  DollarSign,
  FileText,
  Gauge,
  KeyRound,
  Layers,
  LogOut,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  Radio,
  RefreshCw,
  Search,
  Server,
  ShieldCheck,
  Sparkles,
  Trash2,
  X,
  Zap,
} from "lucide-react";
import {
  TimeseriesChart,
  TimeseriesPoint,
} from "@/components/TimeseriesChart";
import { AnimatedNumber, SpotlightCard } from "@/components/MotionPrimitives";

const ADMIN_API_URL =
  process.env.NEXT_PUBLIC_ADMIN_API_URL ?? "http://localhost:8081";

type TabKey = "overview" | "models" | "keys" | "logs";

interface OverviewStats {
  total_requests: number;
  error_rate: number;
  p50_latency_ms: number;
  p95_latency_ms: number;
  p99_latency_ms: number;
  total_cost_usd: number;
  cache_hit_rate: number;
}

interface ModelStat {
  provider: string;
  model: string;
  requests: number;
  errors: number;
  avg_latency_ms: number;
  total_cost_usd: number;
}

interface APIKeyItem {
  id: string;
  project_id: string;
  name: string;
  key_prefix: string;
  rate_limit_rpm: number;
  daily_budget_usd: number;
  monthly_budget_usd: number;
  allowed_models: string[];
  revoked_at?: string;
  created_at: string;
  last_used_at?: string;
}

interface LogEntry {
  request_id: string;
  ts: string;
  project_id: string;
  api_key_id: string;
  provider: string;
  model: string;
  status_code: number;
  error_type: string;
  latency_ms: number;
  ttfb_ms: number;
  prompt_tokens: number;
  completion_tokens: number;
  cost_usd: number;
  cache_status: string;
  streamed: number;
  fallback_used: number;
  prompt: string;
  response: string;
}

interface ProviderHealth {
  status: string;
  providers: Record<string, string>;
}

const navItems: {
  id: TabKey;
  label: string;
  desc: string;
  icon: typeof Activity;
}[] = [
  { id: "overview", label: "Overview", desc: "Live telemetry & KPIs", icon: Activity },
  { id: "models", label: "Models & Health", desc: "Cost, latency & uptime", icon: Cpu },
  { id: "keys", label: "API Keys", desc: "Limits, budgets & tokens", icon: KeyRound },
  { id: "logs", label: "Logs Explorer", desc: "ClickHouse request trace", icon: FileText },
];

function MiniSparkline({ color = "#34d399" }: { color?: string }) {
  return (
    <svg viewBox="0 0 80 24" className="h-6 w-20 overflow-visible opacity-90">
      <motion.path
        initial={{ pathLength: 0, opacity: 0.3 }}
        animate={{ pathLength: 1, opacity: 1 }}
        transition={{ duration: 1.1, ease: "easeOut" }}
        d="M2 18 L14 14 L26 16 L38 8 L50 11 L64 4 L78 6"
        fill="none"
        stroke={color}
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function RingGauge({ percent, color = "#22d3ee" }: { percent: number; color?: string }) {
  const clamped = Math.min(Math.max(percent, 0), 100);
  const r = 16;
  const c = 2 * Math.PI * r;
  const offset = c - (clamped / 100) * c;
  return (
    <svg viewBox="0 0 40 40" className="h-11 w-11 -rotate-90">
      <circle cx="20" cy="20" r={r} fill="none" stroke="rgba(255,255,255,0.08)" strokeWidth="4" />
      <motion.circle
        cx="20"
        cy="20"
        r={r}
        fill="none"
        stroke={color}
        strokeWidth="4"
        strokeDasharray={c}
        initial={{ strokeDashoffset: c }}
        animate={{ strokeDashoffset: offset }}
        transition={{ type: "spring", stiffness: 120, damping: 20 }}
        strokeLinecap="round"
      />
    </svg>
  );
}

export default function DashboardPage() {
  const router = useRouter();
  const [token, setToken] = useState<string | null>(null);
  const [adminEmail, setAdminEmail] = useState<string>("admin@modelgate.local");
  const [activeTab, setActiveTab] = useState<TabKey>("overview");
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [timeRange, setTimeRange] = useState<string>("24h");
  const [metric, setMetric] = useState<string>("requests");
  const [sseConnected, setSseConnected] = useState(false);
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [overview, setOverview] = useState<OverviewStats>({
    total_requests: 0,
    error_rate: 0,
    p50_latency_ms: 0,
    p95_latency_ms: 0,
    p99_latency_ms: 0,
    total_cost_usd: 0,
    cache_hit_rate: 0,
  });
  const [timeseries, setTimeseries] = useState<TimeseriesPoint[]>([]);
  const [models, setModels] = useState<ModelStat[]>([]);
  const [keys, setKeys] = useState<APIKeyItem[]>([]);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [health, setHealth] = useState<ProviderHealth>({
    status: "unknown",
    providers: {},
  });

  // Logs filter & drawer
  const [logQuery, setLogQuery] = useState("");
  const [logModel, setLogModel] = useState("");
  const [logStatus, setLogStatus] = useState("");
  const [selectedLog, setSelectedLog] = useState<LogEntry | null>(null);
  const [copiedField, setCopiedField] = useState<string | null>(null);

  // Create key form
  const [showCreateKey, setShowCreateKey] = useState(false);
  const [keyName, setKeyName] = useState("");
  const [keyRPM, setKeyRPM] = useState("60");
  const [keyDaily, setKeyDaily] = useState("5.00");
  const [keyMonthly, setKeyMonthly] = useState("50.00");
  const [keyModels, setKeyModels] = useState("");
  const [newlyCreatedKey, setNewlyCreatedKey] = useState<string | null>(null);
  const [copiedKey, setCopiedKey] = useState(false);

  const authFetch = useCallback(
    async (path: string, init?: RequestInit) => {
      if (!token) throw new Error("No token");
      const res = await fetch(`${ADMIN_API_URL}${path}`, {
        ...init,
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${token}`,
          ...(init?.headers ?? {}),
        },
      });
      if (res.status === 401) {
        localStorage.removeItem("modelgate_admin_token");
        router.replace("/login");
        throw new Error("Session expired");
      }
      return res;
    },
    [token, router]
  );

  useEffect(() => {
    const stored = localStorage.getItem("modelgate_admin_token");
    if (!stored) {
      router.replace("/login");
      return;
    }
    setToken(stored);
    try {
      const u = JSON.parse(localStorage.getItem("modelgate_admin_user") ?? "{}");
      if (u?.email) setAdminEmail(u.email);
    } catch {
      // ignore
    }
  }, [router]);

  const loadDashboardData = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    setApiError(null);

    try {
      const [ovRes, tsRes, modRes, keyRes, logRes, hlRes] = await Promise.all([
        authFetch(`/admin/stats/overview?range=${timeRange}`),
        authFetch(`/admin/stats/timeseries?metric=${metric}&range=${timeRange}`),
        authFetch(`/admin/stats/models?range=${timeRange}`),
        authFetch(`/admin/keys`),
        authFetch(
          `/admin/logs?q=${encodeURIComponent(logQuery)}&model=${encodeURIComponent(
            logModel
          )}&status=${encodeURIComponent(logStatus)}&limit=50`
        ),
        authFetch(`/admin/providers/health`),
      ]);

      if (ovRes.ok) setOverview(await ovRes.json());
      if (tsRes.ok) {
        const d = await tsRes.json();
        setTimeseries(d.data ?? []);
      }
      if (modRes.ok) {
        const d = await modRes.json();
        setModels(d.data ?? []);
      }
      if (keyRes.ok) {
        const d = await keyRes.json();
        setKeys(d.data ?? []);
      }
      if (logRes.ok) {
        const d = await logRes.json();
        setLogs(d.data ?? []);
      }
      if (hlRes.ok) {
        setHealth(await hlRes.json());
      }
    } catch (err) {
      if (err instanceof Error && err.message === "Session expired") return;
      setApiError(
        `Admin API reachable, but backing databases (ClickHouse/Postgres) are offline. Start Docker Desktop & run "docker-compose up -d" for live data.`
      );
    } finally {
      setLoading(false);
    }
  }, [token, timeRange, metric, logQuery, logModel, logStatus, authFetch]);

  useEffect(() => {
    loadDashboardData();
  }, [loadDashboardData]);

  useEffect(() => {
    if (!token) return;
    const es = new EventSource(
      `${ADMIN_API_URL}/admin/stream/metrics?token=${encodeURIComponent(token)}`
    );
    es.onopen = () => setSseConnected(true);
    es.onmessage = (ev) => {
      try {
        const parsed = JSON.parse(ev.data) as OverviewStats;
        setSseConnected(true);
        if (timeRange === "1h") {
          setOverview(parsed);
        }
      } catch {
        // ignore
      }
    };
    es.onerror = () => setSseConnected(false);
    return () => {
      es.close();
      setSseConnected(false);
    };
  }, [token, timeRange]);

  async function handleCreateKey(e: FormEvent) {
    e.preventDefault();
    try {
      const allowed = keyModels
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean);
      const res = await authFetch("/admin/keys", {
        method: "POST",
        body: JSON.stringify({
          name: keyName.trim(),
          rate_limit_rpm: Number(keyRPM) || 60,
          daily_budget_usd: Number(keyDaily) || 5,
          monthly_budget_usd: Number(keyMonthly) || 50,
          allowed_models: allowed,
        }),
      });
      const data = await res.json();
      if (!res.ok) {
        setApiError(data?.error?.message ?? "Failed to create key");
        return;
      }
      setNewlyCreatedKey(data.key);
      setCopiedKey(false);
      setKeyName("");
      setShowCreateKey(false);
      loadDashboardData();
    } catch {
      setApiError("Failed to create key — ensure PostgreSQL is running.");
    }
  }

  async function handleRevokeKey(id: string) {
    try {
      const res = await authFetch(`/admin/keys/${encodeURIComponent(id)}`, {
        method: "DELETE",
      });
      if (res.ok) {
        loadDashboardData();
      }
    } catch {
      setApiError("Failed to revoke key");
    }
  }

  function handleLogout() {
    localStorage.removeItem("modelgate_admin_token");
    localStorage.removeItem("modelgate_admin_user");
    router.push("/login");
  }

  function copyKey() {
    if (!newlyCreatedKey) return;
    navigator.clipboard.writeText(newlyCreatedKey);
    setCopiedKey(true);
    setTimeout(() => setCopiedKey(false), 2000);
  }

  function copyText(field: string, text: string) {
    navigator.clipboard.writeText(text);
    setCopiedField(field);
    setTimeout(() => setCopiedField(null), 1500);
  }

  const maxModelReqs = Math.max(...models.map((m) => m.requests), 1);
  const activeTabMeta = navItems.find((n) => n.id === activeTab)!;
  const maxLatency = Math.max(overview.p99_latency_ms, 100);

  return (
    <div className="relative flex min-h-screen w-full overflow-x-hidden bg-[#04060a] text-[#e6edf7]">
      {/* Ambient Background */}
      <div
        aria-hidden
        className="pointer-events-none fixed inset-0 bg-grid-pattern opacity-55"
      />
      <motion.div
        aria-hidden
        animate={{ x: [0, 30, -15, 0], y: [0, 20, -10, 0] }}
        transition={{ duration: 18, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none fixed -top-40 left-40 h-[440px] w-[45vw] rounded-full bg-emerald-500/10 blur-[130px]"
      />
      <motion.div
        aria-hidden
        animate={{ x: [0, -25, 15, 0], y: [0, -20, 15, 0] }}
        transition={{ duration: 20, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none fixed bottom-0 right-0 h-[420px] w-[42vw] rounded-full bg-cyan-500/10 blur-[130px]"
      />

      {/* Left Control Sidebar (Desktop - Collapsible) */}
      <AnimatePresence initial={false}>
        {sidebarOpen && (
          <motion.aside
            initial={{ width: 0, opacity: 0 }}
            animate={{ width: 288, opacity: 1 }}
            exit={{ width: 0, opacity: 0 }}
            transition={{ type: "spring", stiffness: 340, damping: 32 }}
            className="sticky top-0 z-30 hidden h-screen shrink-0 overflow-hidden border-r border-white/10 bg-[#070a11]/90 backdrop-blur-xl lg:block"
          >
            <div className="flex h-full w-72 flex-col justify-between p-5">
              <div>
                {/* Brand + Close Sidebar Button */}
                <div className="flex items-center justify-between px-2 py-1">
                  <Link href="/" className="group flex items-center gap-3">
                    <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400/20 to-cyan-400/20 ring-1 ring-emerald-400/40 transition group-hover:scale-105">
                      <Layers className="h-5 w-5 text-emerald-300" />
                    </span>
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="text-base font-bold tracking-tight text-white">
                          ModelGate
                        </span>
                        <span className="rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 font-mono text-[9px] font-semibold text-emerald-300">
                          PRO
                        </span>
                      </div>
                      <div className="text-[11px] text-slate-500">
                        LLM Control Plane
                      </div>
                    </div>
                  </Link>

                  <button
                    type="button"
                    onClick={() => setSidebarOpen(false)}
                    title="Close sidebar"
                    className="rounded-lg border border-white/10 bg-white/[0.03] p-1.5 text-slate-400 transition hover:border-white/25 hover:text-white"
                  >
                    <PanelLeftClose className="h-4 w-4" />
                  </button>
                </div>

                {/* Navigation */}
                <div className="mt-8 space-y-1.5">
                  <div className="mb-2 px-3 font-mono text-[10px] uppercase tracking-widest text-slate-500">
                    Workspace
                  </div>
                  {navItems.map((item) => {
                    const Icon = item.icon;
                    const isActive = activeTab === item.id;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => setActiveTab(item.id)}
                        className={`relative flex w-full items-center gap-3 rounded-xl px-3.5 py-3 text-left transition ${
                          isActive
                            ? "text-white"
                            : "text-slate-400 hover:bg-white/[0.03] hover:text-slate-200"
                        }`}
                      >
                        {isActive && (
                          <motion.span
                            layoutId="sidebarActiveGlow"
                            transition={{
                              type: "spring",
                              stiffness: 380,
                              damping: 32,
                            }}
                            className="absolute inset-0 rounded-xl border border-emerald-400/35 bg-gradient-to-r from-emerald-500/15 via-cyan-500/10 to-transparent shadow-lg shadow-emerald-500/5"
                          />
                        )}
                        <Icon
                          className={`relative z-10 h-4 w-4 shrink-0 ${
                            isActive ? "text-emerald-300" : "text-slate-500"
                          }`}
                        />
                        <div className="relative z-10">
                          <div className="text-sm font-medium">{item.label}</div>
                          <div className="text-[11px] text-slate-500">
                            {item.desc}
                          </div>
                        </div>
                      </button>
                    );
                  })}
                </div>
              </div>

              {/* Bottom Infrastructure Pulse + Account */}
              <div className="space-y-4">
                <div className="overflow-hidden rounded-2xl border border-white/10 bg-[#05080f] p-4">
                  <div className="flex items-center justify-between">
                    <span className="inline-flex items-center gap-1.5 font-mono text-[11px] text-slate-300">
                      <Radio
                        className={`h-3 w-3 ${
                          sseConnected
                            ? "text-emerald-400 animate-pulse"
                            : "text-amber-400"
                        }`}
                      />
                      Telemetry Stream
                    </span>
                    <span
                      className={`font-mono text-[10px] ${
                        sseConnected ? "text-emerald-400" : "text-amber-300"
                      }`}
                    >
                      {sseConnected ? "LIVE" : "STANDBY"}
                    </span>
                  </div>
                  <div className="relative my-3 h-[2px] w-full overflow-hidden rounded-full bg-white/5">
                    <div className="animate-beam-x h-full w-1/3 bg-gradient-to-r from-transparent via-emerald-400 to-transparent" />
                  </div>
                  <div className="flex items-center justify-between text-[11px] text-slate-400">
                    <span>Gateway :8080</span>
                    <span className="font-mono text-emerald-300">
                      {health.status || "ok"}
                    </span>
                  </div>
                </div>

                <div className="flex items-center justify-between rounded-xl border border-white/10 bg-white/[0.02] px-3 py-2.5">
                  <div className="min-w-0">
                    <div className="truncate text-xs font-medium text-white">
                      {adminEmail}
                    </div>
                    <div className="text-[10px] text-slate-500">
                      Administrator
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={handleLogout}
                    title="Sign out"
                    className="rounded-lg p-2 text-slate-400 transition hover:bg-rose-500/15 hover:text-rose-300"
                  >
                    <LogOut className="h-4 w-4" />
                  </button>
                </div>
              </div>
            </div>
          </motion.aside>
        )}
      </AnimatePresence>

      {/* Mobile Slide-Over Sidebar */}
      <AnimatePresence>
        {mobileMenuOpen && (
          <>
            <motion.div
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              onClick={() => setMobileMenuOpen(false)}
              className="fixed inset-0 z-50 bg-black/65 backdrop-blur-sm lg:hidden"
            />
            <motion.aside
              initial={{ x: "-100%" }}
              animate={{ x: 0 }}
              exit={{ x: "-100%" }}
              transition={{ type: "spring", stiffness: 360, damping: 34 }}
              className="fixed left-0 top-0 z-50 flex h-full w-72 flex-col justify-between border-r border-white/10 bg-[#070a11] p-5 lg:hidden"
            >
              <div>
                <div className="flex items-center justify-between px-2 py-1">
                  <Link href="/" className="flex items-center gap-3">
                    <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400/20 to-cyan-400/20 ring-1 ring-emerald-400/40">
                      <Layers className="h-4 w-4 text-emerald-300" />
                    </span>
                    <span className="text-base font-bold text-white">
                      ModelGate
                    </span>
                  </Link>
                  <button
                    type="button"
                    onClick={() => setMobileMenuOpen(false)}
                    className="rounded-lg border border-white/10 p-1.5 text-slate-400 hover:text-white"
                  >
                    <X className="h-4 w-4" />
                  </button>
                </div>
                <div className="mt-6 space-y-1.5">
                  {navItems.map((item) => {
                    const Icon = item.icon;
                    const isActive = activeTab === item.id;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => {
                          setActiveTab(item.id);
                          setMobileMenuOpen(false);
                        }}
                        className={`flex w-full items-center gap-3 rounded-xl px-3.5 py-3 text-left transition ${
                          isActive
                            ? "border border-emerald-400/35 bg-emerald-500/15 text-white"
                            : "text-slate-400 hover:bg-white/[0.03] hover:text-white"
                        }`}
                      >
                        <Icon
                          className={`h-4 w-4 ${
                            isActive ? "text-emerald-300" : "text-slate-500"
                          }`}
                        />
                        <div>
                          <div className="text-sm font-medium">{item.label}</div>
                          <div className="text-[11px] text-slate-500">
                            {item.desc}
                          </div>
                        </div>
                      </button>
                    );
                  })}
                </div>
              </div>
              <button
                type="button"
                onClick={handleLogout}
                className="inline-flex items-center justify-center gap-2 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-2.5 text-xs font-semibold text-rose-200"
              >
                <LogOut className="h-4 w-4" />
                Sign Out
              </button>
            </motion.aside>
          </>
        )}
      </AnimatePresence>

      {/* Main Content Area */}
      <div className="relative z-10 flex min-w-0 flex-1 flex-col">
        {/* Top Command Header */}
        <header className="sticky top-0 z-30 border-b border-white/10 bg-[#04060a]/85 px-5 py-4 backdrop-blur-xl sm:px-8">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex items-center gap-3">
              {!sidebarOpen && (
                <button
                  type="button"
                  onClick={() => setSidebarOpen(true)}
                  title="Open sidebar"
                  className="hidden items-center justify-center rounded-xl border border-white/10 bg-[#090d16] p-2 text-slate-300 transition hover:border-emerald-400/40 hover:text-white lg:inline-flex"
                >
                  <PanelLeftOpen className="h-4 w-4" />
                </button>
              )}
              <button
                type="button"
                onClick={() => setMobileMenuOpen(true)}
                title="Open menu"
                className="inline-flex items-center justify-center rounded-xl border border-white/10 bg-[#090d16] p-2 text-slate-300 transition hover:border-emerald-400/40 hover:text-white lg:hidden"
              >
                <PanelLeftOpen className="h-4 w-4" />
              </button>
              <div>
                <div className="flex items-center gap-2">
                  <h1 className="text-lg font-bold tracking-tight text-white sm:text-xl">
                    {activeTabMeta.label}
                  </h1>
                  <span className="hidden rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 font-mono text-[10px] text-emerald-300 sm:inline-block">
                    <Sparkles className="mr-1 inline h-2.5 w-2.5" />
                    Control Plane
                  </span>
                </div>
                <p className="text-xs text-slate-400">{activeTabMeta.desc}</p>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2.5">
              {/* Time Window Pills */}
              <div className="flex items-center rounded-xl border border-white/10 bg-[#090d16] p-1">
                {["1h", "24h", "7d", "30d"].map((r) => (
                  <button
                    key={r}
                    type="button"
                    onClick={() => setTimeRange(r)}
                    className={`rounded-lg px-2.5 py-1 font-mono text-xs transition ${
                      timeRange === r
                        ? "bg-gradient-to-r from-emerald-400 to-cyan-400 font-semibold text-slate-950"
                        : "text-slate-400 hover:text-white"
                    }`}
                  >
                    {r}
                  </button>
                ))}
              </div>

              <button
                type="button"
                onClick={loadDashboardData}
                className="inline-flex items-center gap-1.5 rounded-xl border border-white/10 bg-[#090d16] px-3.5 py-2 text-xs font-medium text-slate-200 transition hover:border-emerald-400/40 hover:text-white"
              >
                <RefreshCw
                  className={`h-3.5 w-3.5 ${loading ? "animate-spin text-emerald-400" : ""}`}
                />
                Sync
              </button>

              <Link
                href="/usage"
                className="inline-flex items-center gap-1 rounded-xl border border-white/10 bg-white/[0.03] px-3 py-2 text-xs font-medium text-slate-300 transition hover:bg-white/10 hover:text-white"
              >
                Usage
                <ArrowUpRight className="h-3.5 w-3.5" />
              </Link>
            </div>
          </div>

          {/* Mobile Tab Bar */}
          <div className="mt-3 flex gap-1.5 overflow-x-auto pb-1 lg:hidden">
            {navItems.map((item) => {
              const Icon = item.icon;
              const isActive = activeTab === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => setActiveTab(item.id)}
                  className={`inline-flex shrink-0 items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
                    isActive
                      ? "bg-gradient-to-r from-emerald-400 to-cyan-400 text-slate-950 font-semibold"
                      : "border border-white/10 bg-[#090d16] text-slate-400"
                  }`}
                >
                  <Icon className="h-3.5 w-3.5" />
                  {item.label}
                </button>
              );
            })}
          </div>
        </header>

        {/* Main Workspace Body */}
        <main className="flex-1 p-5 sm:p-8">
          <AnimatePresence>
            {apiError && (
              <motion.div
                initial={{ opacity: 0, y: -8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -8 }}
                className="mb-6 flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-amber-500/35 bg-gradient-to-r from-amber-500/15 to-amber-500/5 px-5 py-3.5 text-xs text-amber-200"
              >
                <div className="flex items-center gap-3">
                  <AlertTriangle className="h-4 w-4 shrink-0 text-amber-400" />
                  <span>{apiError}</span>
                </div>
                <button
                  type="button"
                  onClick={loadDashboardData}
                  className="rounded-lg border border-amber-400/40 px-3 py-1 font-semibold hover:bg-amber-400/10"
                >
                  Retry Sync
                </button>
              </motion.div>
            )}
          </AnimatePresence>

          {/* TAB 1: OVERVIEW */}
          <AnimatePresence mode="wait">
          {activeTab === "overview" && (
            <motion.div
              key="overview"
              initial={{ opacity: 0, y: 14, filter: "blur(6px)" }}
              animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
              exit={{ opacity: 0, y: -10, filter: "blur(6px)" }}
              transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
              className="space-y-6"
            >
              {/* Premium KPI Bento Grid with Cursor Spotlight & Rolling Counters */}
              <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
                {/* Requests Card */}
                <SpotlightCard
                  spotlightColor="rgba(52, 211, 153, 0.16)"
                  className="rounded-2xl border border-white/10 bg-gradient-to-b from-white/[0.04] to-[#090d16] p-5 transition hover:border-emerald-400/40"
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-slate-400">
                      Total Requests
                    </span>
                    <span className="rounded-lg bg-emerald-500/10 p-1.5 text-emerald-400">
                      <Activity className="h-4 w-4" />
                    </span>
                  </div>
                  <div className="mt-3 flex items-end justify-between">
                    <div>
                      <div className="font-mono text-3xl font-bold text-white">
                        <AnimatedNumber value={overview.total_requests} />
                      </div>
                      <div className="mt-1 text-[11px] text-slate-500">
                        Window: last {timeRange}
                      </div>
                    </div>
                    <MiniSparkline color="#34d399" />
                  </div>
                </SpotlightCard>

                {/* Total Cost Card */}
                <SpotlightCard
                  spotlightColor="rgba(34, 211, 238, 0.16)"
                  className="rounded-2xl border border-white/10 bg-gradient-to-b from-white/[0.04] to-[#090d16] p-5 transition hover:border-cyan-400/40"
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-slate-400">
                      Total Spend
                    </span>
                    <span className="rounded-lg bg-cyan-500/10 p-1.5 text-cyan-400">
                      <DollarSign className="h-4 w-4" />
                    </span>
                  </div>
                  <div className="mt-3 flex items-end justify-between">
                    <div>
                      <div className="font-mono text-3xl font-bold text-white">
                        <AnimatedNumber
                          value={overview.total_cost_usd}
                          decimals={4}
                          prefix="$"
                        />
                      </div>
                      <div className="mt-1 text-[11px] text-slate-500">
                        Error rate:{" "}
                        <AnimatedNumber
                          value={overview.error_rate * 100}
                          decimals={2}
                          suffix="%"
                        />
                      </div>
                    </div>
                    <MiniSparkline color="#22d3ee" />
                  </div>
                </SpotlightCard>

                {/* Cache Hit Rate Ring Card */}
                <SpotlightCard
                  spotlightColor="rgba(52, 211, 153, 0.16)"
                  className="rounded-2xl border border-white/10 bg-gradient-to-b from-white/[0.04] to-[#090d16] p-5 transition hover:border-emerald-400/40"
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-slate-400">
                      Cache Hit Rate
                    </span>
                    <span className="rounded-lg bg-emerald-500/10 p-1.5 text-emerald-400">
                      <Zap className="h-4 w-4" />
                    </span>
                  </div>
                  <div className="mt-3 flex items-center justify-between">
                    <div>
                      <div className="font-mono text-3xl font-bold text-white">
                        <AnimatedNumber
                          value={overview.cache_hit_rate * 100}
                          decimals={1}
                          suffix="%"
                        />
                      </div>
                      <div className="mt-1 text-[11px] text-slate-500">
                        $0 provider cost on hits
                      </div>
                    </div>
                    <RingGauge
                      percent={overview.cache_hit_rate * 100}
                      color="#34d399"
                    />
                  </div>
                </SpotlightCard>

                {/* Latency Percentiles Card */}
                <SpotlightCard
                  spotlightColor="rgba(251, 191, 36, 0.14)"
                  className="rounded-2xl border border-white/10 bg-gradient-to-b from-white/[0.04] to-[#090d16] p-5 transition hover:border-amber-400/40"
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-slate-400">
                      Latency Percentiles
                    </span>
                    <span className="rounded-lg bg-amber-500/10 p-1.5 text-amber-400">
                      <Gauge className="h-4 w-4" />
                    </span>
                  </div>
                  <div className="mt-3 space-y-2 font-mono text-xs">
                    {[
                      { label: "P50", val: overview.p50_latency_ms, color: "bg-emerald-400" },
                      { label: "P95", val: overview.p95_latency_ms, color: "bg-cyan-400" },
                      { label: "P99", val: overview.p99_latency_ms, color: "bg-amber-400" },
                    ].map((row) => (
                      <div key={row.label} className="flex items-center gap-2">
                        <span className="w-7 text-slate-400">{row.label}</span>
                        <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-white/10">
                          <motion.div
                            initial={{ width: 0 }}
                            animate={{
                              width: `${Math.min((row.val / maxLatency) * 100, 100)}%`,
                            }}
                            transition={{ type: "spring", stiffness: 120, damping: 20 }}
                            className={`h-full rounded-full ${row.color}`}
                          />
                        </div>
                        <span className="w-14 text-right text-white">
                          <AnimatedNumber value={row.val} suffix="ms" />
                        </span>
                      </div>
                    ))}
                  </div>
                </SpotlightCard>
              </div>

              {/* Timeseries + Provider Health */}
              <div className="grid gap-6 xl:grid-cols-12">
                <SpotlightCard
                  hoverLift={false}
                  spotlightColor="rgba(34, 211, 238, 0.08)"
                  className="rounded-2xl border border-white/10 bg-[#090d16]/90 p-6 xl:col-span-8"
                >
                  <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
                    <div>
                      <h2 className="text-base font-semibold text-white">
                        Real-Time Gateway Telemetry
                      </h2>
                      <p className="text-xs text-slate-400">
                        ClickHouse{" "}
                        <code className="text-emerald-300">llm_requests</code>{" "}
                        time-series aggregation
                      </p>
                    </div>
                    <div className="flex items-center gap-1 rounded-xl border border-white/10 bg-[#05080f] p-1">
                      {[
                        { id: "requests", label: "Requests" },
                        { id: "latency_p95", label: "P95 ms" },
                        { id: "cost_usd", label: "Cost $" },
                        { id: "error_rate", label: "Errors %" },
                      ].map((m) => (
                        <button
                          key={m.id}
                          type="button"
                          onClick={() => setMetric(m.id)}
                          className={`relative rounded-lg px-3 py-1 font-mono text-[11px] transition ${
                            metric === m.id
                              ? "font-semibold text-emerald-300"
                              : "text-slate-400 hover:text-white"
                          }`}
                        >
                          {metric === m.id && (
                            <motion.span
                              layoutId="activeMetricPill"
                              transition={{ type: "spring", stiffness: 420, damping: 32 }}
                              className="absolute inset-0 rounded-lg bg-emerald-500/20"
                            />
                          )}
                          <span className="relative z-10">{m.label}</span>
                        </button>
                      ))}
                    </div>
                  </div>
                  <TimeseriesChart data={timeseries} metric={metric} />
                </SpotlightCard>

                {/* Provider Health & Key Summary */}
                <SpotlightCard
                  hoverLift={false}
                  spotlightColor="rgba(52, 211, 153, 0.1)"
                  className="flex flex-col justify-between rounded-2xl border border-white/10 bg-[#090d16]/90 p-6 xl:col-span-4"
                >
                  <div>
                    <div className="flex items-center justify-between">
                      <h2 className="text-base font-semibold text-white">
                        Provider Health Matrix
                      </h2>
                      <span className="rounded-full border border-white/10 bg-white/[0.04] px-2.5 py-0.5 font-mono text-[11px] text-slate-300">
                        {health.status}
                      </span>
                    </div>
                    <p className="mt-1 text-xs text-slate-400">
                      Upstream status from Gateway <code>/healthz</code>
                    </p>

                    <div className="mt-5 space-y-2.5">
                      {Object.keys(health.providers ?? {}).length === 0 ? (
                        <div className="rounded-xl border border-dashed border-white/10 p-4 text-xs text-slate-500">
                          Gateway health unavailable.
                        </div>
                      ) : (
                        Object.entries(health.providers).map(([name, st], idx) => {
                          const isUp = st === "up";
                          return (
                            <motion.div
                              key={name}
                              initial={{ opacity: 0, x: 12 }}
                              animate={{ opacity: 1, x: 0 }}
                              transition={{ delay: idx * 0.08 }}
                              whileHover={{ x: 3 }}
                              className="flex items-center justify-between rounded-xl border border-white/10 bg-[#05080f] px-4 py-3 transition hover:border-white/20"
                            >
                              <div className="flex items-center gap-3">
                                <span className="relative flex h-2.5 w-2.5">
                                  {isUp && (
                                    <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                                  )}
                                  <span
                                    className={`relative inline-flex h-2.5 w-2.5 rounded-full ${
                                      isUp
                                        ? "bg-emerald-400 shadow-[0_0_10px_#34d399]"
                                        : "bg-rose-400/80"
                                    }`}
                                  />
                                </span>
                                <span className="font-mono text-sm font-medium capitalize text-white">
                                  {name}
                                </span>
                              </div>
                              <span
                                className={`rounded-full px-2.5 py-0.5 font-mono text-[11px] ${
                                  isUp
                                    ? "bg-emerald-500/15 text-emerald-300"
                                    : "bg-rose-500/15 text-rose-300"
                                }`}
                              >
                                {st}
                              </span>
                            </motion.div>
                          );
                        })
                      )}
                    </div>
                  </div>

                  <div className="mt-6 flex items-center justify-between rounded-xl border border-emerald-500/20 bg-gradient-to-r from-emerald-500/10 to-cyan-500/5 p-4">
                    <div>
                      <div className="flex items-center gap-1.5 text-xs font-medium text-emerald-300">
                        <ShieldCheck className="h-4 w-4" />
                        Active Mode 1 Keys
                      </div>
                      <div className="mt-1 font-mono text-2xl font-bold text-white">
                        <AnimatedNumber
                          value={keys.filter((k) => !k.revoked_at).length}
                        />
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => setActiveTab("keys")}
                      className="rounded-lg border border-emerald-400/30 bg-emerald-500/15 px-3 py-1.5 text-xs font-semibold text-emerald-200 transition hover:bg-emerald-500/25"
                    >
                      Manage →
                    </button>
                  </div>
                </SpotlightCard>
              </div>
            </motion.div>
          )}

          {/* TAB 2: MODELS & PROVIDERS */}
          {activeTab === "models" && (
            <motion.div
              key="models"
              initial={{ opacity: 0, y: 14, filter: "blur(6px)" }}
              animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
              exit={{ opacity: 0, y: -10, filter: "blur(6px)" }}
              transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
              className="space-y-6"
            >
              <div className="rounded-2xl border border-white/10 bg-[#090d16]/90 p-6">
                <div className="mb-5 flex items-center justify-between">
                  <div>
                    <h2 className="text-lg font-semibold text-white">
                      Model Performance & Cost Breakdown
                    </h2>
                    <p className="text-xs text-slate-400">
                      Aggregated across OpenAI, Gemini, and Ollama for the last{" "}
                      {timeRange}
                    </p>
                  </div>
                  <Server className="h-5 w-5 text-cyan-400" />
                </div>

                <div className="overflow-x-auto">
                  <table className="w-full text-left text-sm">
                    <thead>
                      <tr className="border-b border-white/10 text-xs uppercase tracking-wider text-slate-400">
                        <th className="pb-3 pr-4">Provider</th>
                        <th className="pb-3 pr-4">Model</th>
                        <th className="pb-3 pr-4">Traffic Share</th>
                        <th className="pb-3 pr-4">Errors</th>
                        <th className="pb-3 pr-4">Avg Latency</th>
                        <th className="pb-3">Total Cost</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-white/5 font-mono text-xs">
                      {models.length === 0 ? (
                        <tr>
                          <td
                            colSpan={6}
                            className="py-12 text-center text-slate-500"
                          >
                            No model traffic recorded yet.
                          </td>
                        </tr>
                      ) : (
                        models.map((m) => (
                          <tr
                            key={`${m.provider}-${m.model}`}
                            className="transition hover:bg-white/[0.025]"
                          >
                            <td className="py-3.5 pr-4 capitalize text-emerald-300">
                              {m.provider}
                            </td>
                            <td className="py-3.5 pr-4 font-semibold text-white">
                              {m.model}
                            </td>
                            <td className="py-3.5 pr-4">
                              <div className="flex items-center gap-3">
                                <span className="w-12">
                                  {m.requests.toLocaleString()}
                                </span>
                                <div className="h-1.5 w-28 overflow-hidden rounded-full bg-white/10">
                                  <div
                                    style={{
                                      width: `${(m.requests / maxModelReqs) * 100}%`,
                                    }}
                                    className="h-full rounded-full bg-gradient-to-r from-emerald-400 to-cyan-400"
                                  />
                                </div>
                              </div>
                            </td>
                            <td className="py-3.5 pr-4 text-rose-300">
                              {m.errors}
                            </td>
                            <td className="py-3.5 pr-4 text-slate-300">
                              {Math.round(m.avg_latency_ms)} ms
                            </td>
                            <td className="py-3.5 text-emerald-300">
                              ${m.total_cost_usd.toFixed(6)}
                            </td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            </motion.div>
          )}

          {/* TAB 3: API KEYS */}
          {activeTab === "keys" && (
            <motion.div
              key="keys"
              initial={{ opacity: 0, y: 14 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.35 }}
              className="space-y-6"
            >
              <AnimatePresence>
                {newlyCreatedKey && (
                  <motion.div
                    initial={{ opacity: 0, y: -10 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: -10 }}
                    className="rounded-2xl border border-emerald-400/50 bg-emerald-500/10 p-5 shadow-xl"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-semibold text-emerald-300">
                          New ModelGate API Key Created (shown once — save now)
                        </div>
                        <div className="mt-2 break-all font-mono text-sm text-white">
                          {newlyCreatedKey}
                        </div>
                      </div>
                      <div className="flex items-center gap-2">
                        <button
                          type="button"
                          onClick={copyKey}
                          className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 transition hover:bg-emerald-400"
                        >
                          {copiedKey ? (
                            <>
                              <Check className="h-3.5 w-3.5" />
                              Copied
                            </>
                          ) : (
                            <>
                              <Copy className="h-3.5 w-3.5" />
                              Copy Key
                            </>
                          )}
                        </button>
                        <button
                          type="button"
                          onClick={() => setNewlyCreatedKey(null)}
                          className="rounded-xl border border-white/15 p-2 text-slate-300 hover:bg-white/10"
                        >
                          <X className="h-4 w-4" />
                        </button>
                      </div>
                    </div>
                  </motion.div>
                )}
              </AnimatePresence>

              <div className="rounded-2xl border border-white/10 bg-[#090d16]/90 p-6">
                <div className="mb-6 flex flex-wrap items-center justify-between gap-4">
                  <div>
                    <h2 className="text-lg font-semibold text-white">
                      ModelGate API Keys (Mode 1)
                    </h2>
                    <p className="text-xs text-slate-400">
                      SHA-256 hashed keys stored in PostgreSQL with per-key RPM
                      and USD budget caps.
                    </p>
                  </div>

                  <button
                    type="button"
                    onClick={() => setShowCreateKey((v) => !v)}
                    className="inline-flex items-center gap-2 rounded-xl bg-gradient-to-r from-emerald-400 to-cyan-400 px-4 py-2.5 text-xs font-semibold text-slate-950 shadow-lg shadow-emerald-500/20 transition hover:brightness-110"
                  >
                    <Plus className="h-4 w-4" />
                    Issue New Key
                  </button>
                </div>

                <AnimatePresence>
                  {showCreateKey && (
                    <motion.form
                      initial={{ opacity: 0, height: 0 }}
                      animate={{ opacity: 1, height: "auto" }}
                      exit={{ opacity: 0, height: 0 }}
                      onSubmit={handleCreateKey}
                      className="mb-6 overflow-hidden rounded-2xl border border-white/10 bg-[#05080f] p-5"
                    >
                      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                        <div>
                          <label className="mb-1.5 block text-[11px] uppercase text-slate-400">
                            Key Name *
                          </label>
                          <input
                            required
                            value={keyName}
                            onChange={(e) => setKeyName(e.target.value)}
                            placeholder="Friend 1 - Notes App"
                            className="w-full rounded-xl border border-white/10 bg-[#090d16] px-3 py-2.5 text-xs text-white outline-none focus:border-emerald-400"
                          />
                        </div>
                        <div>
                          <label className="mb-1.5 block text-[11px] uppercase text-slate-400">
                            Rate Limit (RPM)
                          </label>
                          <input
                            type="number"
                            value={keyRPM}
                            onChange={(e) => setKeyRPM(e.target.value)}
                            className="w-full rounded-xl border border-white/10 bg-[#090d16] px-3 py-2.5 text-xs text-white outline-none focus:border-emerald-400"
                          />
                        </div>
                        <div>
                          <label className="mb-1.5 block text-[11px] uppercase text-slate-400">
                            Daily Budget ($)
                          </label>
                          <input
                            type="number"
                            step="0.01"
                            value={keyDaily}
                            onChange={(e) => setKeyDaily(e.target.value)}
                            className="w-full rounded-xl border border-white/10 bg-[#090d16] px-3 py-2.5 text-xs text-white outline-none focus:border-emerald-400"
                          />
                        </div>
                        <div>
                          <label className="mb-1.5 block text-[11px] uppercase text-slate-400">
                            Monthly Budget ($)
                          </label>
                          <input
                            type="number"
                            step="0.01"
                            value={keyMonthly}
                            onChange={(e) => setKeyMonthly(e.target.value)}
                            className="w-full rounded-xl border border-white/10 bg-[#090d16] px-3 py-2.5 text-xs text-white outline-none focus:border-emerald-400"
                          />
                        </div>
                        <div>
                          <label className="mb-1.5 block text-[11px] uppercase text-slate-400">
                            Allowed Models (csv)
                          </label>
                          <input
                            value={keyModels}
                            onChange={(e) => setKeyModels(e.target.value)}
                            placeholder="all (or gpt-4o-mini)"
                            className="w-full rounded-xl border border-white/10 bg-[#090d16] px-3 py-2.5 text-xs text-white outline-none focus:border-emerald-400"
                          />
                        </div>
                      </div>
                      <div className="mt-4 flex justify-end gap-2">
                        <button
                          type="button"
                          onClick={() => setShowCreateKey(false)}
                          className="rounded-xl border border-white/10 px-4 py-2 text-xs text-slate-300 hover:bg-white/5"
                        >
                          Cancel
                        </button>
                        <button
                          type="submit"
                          className="rounded-xl bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400"
                        >
                          Generate Key
                        </button>
                      </div>
                    </motion.form>
                  )}
                </AnimatePresence>

                <div className="overflow-x-auto">
                  <table className="w-full text-left text-sm">
                    <thead>
                      <tr className="border-b border-white/10 text-xs uppercase tracking-wider text-slate-400">
                        <th className="pb-3 pr-4">Name</th>
                        <th className="pb-3 pr-4">Prefix</th>
                        <th className="pb-3 pr-4">RPM</th>
                        <th className="pb-3 pr-4">Daily / Monthly</th>
                        <th className="pb-3 pr-4">Models</th>
                        <th className="pb-3 pr-4">Status</th>
                        <th className="pb-3 text-right">Action</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-white/5 font-mono text-xs">
                      {keys.length === 0 ? (
                        <tr>
                          <td
                            colSpan={7}
                            className="py-12 text-center text-slate-500"
                          >
                            No API keys found yet.
                          </td>
                        </tr>
                      ) : (
                        keys.map((k) => {
                          const revoked = Boolean(k.revoked_at);
                          return (
                            <tr key={k.id} className="hover:bg-white/[0.025]">
                              <td className="py-3.5 pr-4 font-sans font-medium text-white">
                                {k.name}
                              </td>
                              <td className="py-3.5 pr-4 text-emerald-300">
                                {k.key_prefix}
                              </td>
                              <td className="py-3.5 pr-4 text-slate-300">
                                {k.rate_limit_rpm}
                              </td>
                              <td className="py-3.5 pr-4 text-slate-300">
                                ${k.daily_budget_usd.toFixed(2)} / $
                                {k.monthly_budget_usd.toFixed(2)}
                              </td>
                              <td className="py-3.5 pr-4 text-slate-400">
                                {k.allowed_models?.length > 0
                                  ? k.allowed_models.join(", ")
                                  : "all"}
                              </td>
                              <td className="py-3.5 pr-4">
                                <span
                                  className={`rounded-full px-2.5 py-0.5 text-[11px] ${
                                    revoked
                                      ? "bg-rose-500/15 text-rose-300"
                                      : "bg-emerald-500/15 text-emerald-300"
                                  }`}
                                >
                                  {revoked ? "revoked" : "active"}
                                </span>
                              </td>
                              <td className="py-3.5 text-right">
                                {!revoked && (
                                  <button
                                    type="button"
                                    onClick={() => handleRevokeKey(k.id)}
                                    className="inline-flex items-center gap-1 rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 py-1 text-[11px] text-rose-300 transition hover:bg-rose-500/20"
                                  >
                                    <Trash2 className="h-3 w-3" />
                                    Revoke
                                  </button>
                                )}
                              </td>
                            </tr>
                          );
                        })
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            </motion.div>
          )}

          {/* TAB 4: LOGS EXPLORER */}
          {activeTab === "logs" && (
            <motion.div
              key="logs"
              initial={{ opacity: 0, y: 14 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.35 }}
              className="space-y-6"
            >
              <div className="rounded-2xl border border-white/10 bg-[#090d16]/90 p-6">
                <div className="mb-5 flex flex-wrap items-center justify-between gap-4">
                  <div>
                    <h2 className="text-lg font-semibold text-white">
                      ClickHouse Request Trace Explorer
                    </h2>
                    <p className="text-xs text-slate-400">
                      Click any request row to open the full prompt &amp;
                      response inspector.
                    </p>
                  </div>

                  <div className="flex flex-wrap items-center gap-2.5">
                    <div className="relative">
                      <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-500" />
                      <input
                        value={logQuery}
                        onChange={(e) => setLogQuery(e.target.value)}
                        placeholder="Search prompt, response, or req_id"
                        className="w-64 rounded-xl border border-white/10 bg-[#05080f] py-2 pl-9 pr-3 text-xs text-white placeholder-slate-500 outline-none focus:border-emerald-400"
                      />
                    </div>
                    <input
                      value={logModel}
                      onChange={(e) => setLogModel(e.target.value)}
                      placeholder="Model"
                      className="w-32 rounded-xl border border-white/10 bg-[#05080f] px-3 py-2 text-xs text-white placeholder-slate-500 outline-none focus:border-emerald-400"
                    />
                    <input
                      value={logStatus}
                      onChange={(e) => setLogStatus(e.target.value)}
                      placeholder="Status"
                      className="w-24 rounded-xl border border-white/10 bg-[#05080f] px-3 py-2 text-xs text-white placeholder-slate-500 outline-none focus:border-emerald-400"
                    />
                  </div>
                </div>

                <div className="overflow-x-auto">
                  <table className="w-full text-left text-sm">
                    <thead>
                      <tr className="border-b border-white/10 text-xs uppercase tracking-wider text-slate-400">
                        <th className="pb-3 pr-4">Time</th>
                        <th className="pb-3 pr-4">Request ID</th>
                        <th className="pb-3 pr-4">Provider / Model</th>
                        <th className="pb-3 pr-4">Status</th>
                        <th className="pb-3 pr-4">Latency</th>
                        <th className="pb-3 pr-4">Tokens</th>
                        <th className="pb-3 pr-4">Cache</th>
                        <th className="pb-3">Cost</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-white/5 font-mono text-xs">
                      {logs.length === 0 ? (
                        <tr>
                          <td
                            colSpan={8}
                            className="py-12 text-center text-slate-500"
                          >
                            No matching request logs found.
                          </td>
                        </tr>
                      ) : (
                        logs.map((log) => (
                          <tr
                            key={log.request_id + log.ts}
                            onClick={() => setSelectedLog(log)}
                            className="cursor-pointer transition hover:bg-white/[0.04]"
                          >
                            <td className="py-3 pr-4 text-slate-400">
                              {log.ts}
                            </td>
                            <td className="py-3 pr-4 text-cyan-300">
                              {log.request_id}
                            </td>
                            <td className="py-3 pr-4">
                              <span className="text-emerald-300">
                                {log.provider || "-"}
                              </span>
                              <span className="text-slate-500"> / </span>
                              <span className="text-white">{log.model}</span>
                            </td>
                            <td className="py-3 pr-4">
                              <span
                                className={`rounded-md px-2 py-0.5 text-[11px] ${
                                  log.status_code < 400
                                    ? "bg-emerald-500/15 text-emerald-300"
                                    : "bg-rose-500/15 text-rose-300"
                                }`}
                              >
                                {log.status_code}
                              </span>
                            </td>
                            <td className="py-3 pr-4 text-slate-300">
                              {log.latency_ms} ms
                            </td>
                            <td className="py-3 pr-4 text-slate-300">
                              {log.prompt_tokens} / {log.completion_tokens}
                            </td>
                            <td className="py-3 pr-4">
                              <span className="rounded bg-white/5 px-2 py-0.5 text-[11px] text-slate-300">
                                {log.cache_status}
                              </span>
                            </td>
                            <td className="py-3 text-emerald-300">
                              ${log.cost_usd.toFixed(6)}
                            </td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            </motion.div>
          )}
          </AnimatePresence>
        </main>
      </div>

      {/* Slide-Over Log Inspector Drawer */}
      <AnimatePresence>
        {selectedLog && (
          <>
            <motion.div
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              onClick={() => setSelectedLog(null)}
              className="fixed inset-0 z-50 bg-black/65 backdrop-blur-sm"
            />
            <motion.aside
              initial={{ x: "100%" }}
              animate={{ x: 0 }}
              exit={{ x: "100%" }}
              transition={{ type: "spring", stiffness: 360, damping: 34 }}
              className="fixed right-0 top-0 z-50 flex h-full w-full max-w-xl flex-col border-l border-white/15 bg-[#090d16] p-6 shadow-2xl"
            >
              <div className="flex items-center justify-between border-b border-white/10 pb-4">
                <div>
                  <div className="font-mono text-xs text-cyan-300">
                    {selectedLog.request_id}
                  </div>
                  <h3 className="mt-1 text-lg font-semibold text-white">
                    Request Inspector
                  </h3>
                </div>
                <button
                  type="button"
                  onClick={() => setSelectedLog(null)}
                  className="rounded-xl border border-white/10 p-2 text-slate-400 hover:bg-white/10 hover:text-white"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>

              <div className="mt-5 flex-1 space-y-5 overflow-y-auto pr-1">
                <div className="grid grid-cols-2 gap-3 font-mono text-xs">
                  <div className="rounded-xl border border-white/10 bg-[#05080f] p-3">
                    <div className="text-slate-500">Provider / Model</div>
                    <div className="mt-1 text-white">
                      {selectedLog.provider} / {selectedLog.model}
                    </div>
                  </div>
                  <div className="rounded-xl border border-white/10 bg-[#05080f] p-3">
                    <div className="text-slate-500">Status / Latency</div>
                    <div className="mt-1 text-emerald-300">
                      {selectedLog.status_code} · {selectedLog.latency_ms} ms
                    </div>
                  </div>
                  <div className="rounded-xl border border-white/10 bg-[#05080f] p-3">
                    <div className="text-slate-500">Tokens (in / out)</div>
                    <div className="mt-1 text-white">
                      {selectedLog.prompt_tokens} /{" "}
                      {selectedLog.completion_tokens}
                    </div>
                  </div>
                  <div className="rounded-xl border border-white/10 bg-[#05080f] p-3">
                    <div className="text-slate-500">Cost / Cache</div>
                    <div className="mt-1 text-emerald-300">
                      ${selectedLog.cost_usd.toFixed(6)} ·{" "}
                      {selectedLog.cache_status}
                    </div>
                  </div>
                </div>

                <div>
                  <div className="mb-2 flex items-center justify-between">
                    <span className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                      Prompt
                    </span>
                    <button
                      type="button"
                      onClick={() => copyText("prompt", selectedLog.prompt)}
                      className="inline-flex items-center gap-1 text-[11px] text-slate-400 hover:text-white"
                    >
                      {copiedField === "prompt" ? (
                        <Check className="h-3 w-3 text-emerald-400" />
                      ) : (
                        <Copy className="h-3 w-3" />
                      )}
                      Copy
                    </button>
                  </div>
                  <pre className="whitespace-pre-wrap rounded-xl border border-white/10 bg-[#05080f] p-4 font-mono text-xs leading-relaxed text-slate-200">
                    {selectedLog.prompt || "(empty)"}
                  </pre>
                </div>

                <div>
                  <div className="mb-2 flex items-center justify-between">
                    <span className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                      Response
                    </span>
                    <button
                      type="button"
                      onClick={() => copyText("response", selectedLog.response)}
                      className="inline-flex items-center gap-1 text-[11px] text-slate-400 hover:text-white"
                    >
                      {copiedField === "response" ? (
                        <Check className="h-3 w-3 text-emerald-400" />
                      ) : (
                        <Copy className="h-3 w-3" />
                      )}
                      Copy
                    </button>
                  </div>
                  <pre className="whitespace-pre-wrap rounded-xl border border-white/10 bg-[#05080f] p-4 font-mono text-xs leading-relaxed text-emerald-100">
                    {selectedLog.response ||
                      (selectedLog.error_type
                        ? `Error: ${selectedLog.error_type}`
                        : "(empty or streamed)")}
                  </pre>
                </div>
              </div>
            </motion.aside>
          </>
        )}
      </AnimatePresence>
    </div>
  );
}
