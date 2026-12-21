"use client";

import { useState } from "react";
import Link from "next/link";
import { motion, AnimatePresence } from "framer-motion";
import {
  Activity,
  ArrowRight,
  ArrowUpRight,
  Cpu,
  Database,
  Gauge,
  GitBranch,
  KeyRound,
  Layers,
  LayoutDashboard,
  Lock,
  Radio,
  ShieldCheck,
  Sparkles,
  Terminal,
  Zap,
} from "lucide-react";

const features = [
  {
    icon: Terminal,
    tag: "OpenAI Compatible",
    title: "Drop-in Proxy & SSE Streaming",
    description:
      "Point any OpenAI SDK at ModelGate by changing only base_url and api_key. Full JSON and chunked SSE passthrough with zero SDK lock-in.",
  },
  {
    icon: Gauge,
    tag: "Redis Lua",
    title: "Atomic Rate Limits & Budgets",
    description:
      "Token-bucket Lua scripts enforce per-key RPM, while atomic daily and monthly USD caps block runaway spend before the provider call.",
  },
  {
    icon: Zap,
    tag: "Exact Cache",
    title: "Sub-Millisecond Cache Hits",
    description:
      "Project-isolated Redis caching serves repeated low-temperature prompts instantly at $0 provider cost.",
  },
  {
    icon: GitBranch,
    tag: "Resilience",
    title: "Aliases, Retries & Circuit Breakers",
    description:
      "Route smart, fast, or cheap aliases across OpenAI, Gemini, and Ollama with exponential backoff and automatic outage failover.",
  },
  {
    icon: Database,
    tag: "ClickHouse",
    title: "Kafka → ClickHouse Analytics",
    description:
      "Non-blocking event publishing feeds a batched ClickHouse ingestor with dead-letter queues and per-minute materialized rollups.",
  },
  {
    icon: KeyRound,
    tag: "Mode 1 Auth",
    title: "Hashed Keys & Self-Service Usage",
    description:
      "Issue SHA-256 hashed mg_live_ keys with model allowlists, and let users inspect their remaining quota via /v1/usage.",
  },
];

const portals = [
  {
    href: "/login",
    badge: "JWT Auth",
    title: "Admin Login",
    description:
      "Sign in with your admin credentials to unlock key creation, provider health, and live ClickHouse analytics.",
    cta: "Sign in now",
    icon: Lock,
    accent:
      "from-emerald-400/20 to-emerald-500/5 border-emerald-500/30 hover:border-emerald-400/70",
    iconColor: "text-emerald-300",
    badgeColor: "text-emerald-300 border-emerald-500/30 bg-emerald-500/10",
  },
  {
    href: "/dashboard",
    badge: "Control Plane",
    title: "Admin Dashboard",
    description:
      "Monitor requests/min, p95 latency, model spend, SSE live stream, API keys, and searchable request logs.",
    cta: "Open dashboard",
    icon: LayoutDashboard,
    accent:
      "from-cyan-400/20 to-cyan-500/5 border-cyan-500/30 hover:border-cyan-400/70",
    iconColor: "text-cyan-300",
    badgeColor: "text-cyan-300 border-cyan-500/30 bg-cyan-500/10",
  },
  {
    href: "/usage",
    badge: "Public Portal",
    title: "Check My Usage",
    description:
      "Paste any mg_live_ key to inspect remaining daily/monthly budget, current RPM usage, and reset schedule.",
    cta: "Check key usage",
    icon: Gauge,
    accent:
      "from-amber-400/20 to-amber-500/5 border-amber-500/30 hover:border-amber-400/70",
    iconColor: "text-amber-300",
    badgeColor: "text-amber-300 border-amber-500/30 bg-amber-500/10",
  },
];

const pipelineSteps = [
  {
    num: "01",
    label: "Client App",
    sub: "OpenAI SDK / curl",
    detail: "Bearer mg_live_...",
  },
  {
    num: "02",
    label: "ModelGate (Go)",
    sub: "Auth · Rate Limit · Budget · Cache",
    detail: "< 3ms gateway overhead",
  },
  {
    num: "03",
    label: "Router & Breaker",
    sub: "OpenAI · Gemini · Ollama",
    detail: "Auto-failover + backoff",
  },
  {
    num: "04",
    label: "Kafka → ClickHouse",
    sub: "Async Logs & 1m Rollups",
    detail: "DLQ + batch ingestor",
  },
];

type AliasKey = "smart" | "fast" | "cheap";

const aliasConfigs: Record<
  AliasKey,
  {
    chain: string[];
    provider: string;
    cache: string;
    fallback: string;
    cost: string;
    latency: string;
    prompt: string;
  }
> = {
  smart: {
    chain: ["gpt-4o", "gemini-2.5-pro", "llama3.2"],
    provider: "gemini",
    cache: "MISS",
    fallback: "true",
    cost: "$0.002140",
    latency: "412ms",
    prompt: "Analyze architecture tradeoffs",
  },
  fast: {
    chain: ["gpt-4o-mini", "gemini-2.5-flash", "llama3.2"],
    provider: "cache",
    cache: "HIT",
    fallback: "false",
    cost: "$0.000000",
    latency: "2.1ms",
    prompt: "Summarize error logs",
  },
  cheap: {
    chain: ["llama3.2", "gemini-2.5-flash", "gpt-4o-mini"],
    provider: "ollama",
    cache: "MISS",
    fallback: "false",
    cost: "$0.000000",
    latency: "185ms",
    prompt: "Classify support ticket",
  },
};

const fadeUp = {
  hidden: { opacity: 0, y: 24 },
  visible: (i = 0) => ({
    opacity: 1,
    y: 0,
    transition: {
      duration: 0.55,
      delay: i * 0.08,
      ease: [0.22, 1, 0.36, 1] as const,
    },
  }),
};

export default function LandingPage() {
  const [activeAlias, setActiveAlias] = useState<AliasKey>("smart");
  const current = aliasConfigs[activeAlias];

  return (
    <div className="relative min-h-screen w-full overflow-x-hidden bg-[#05070b] text-[#e6edf7]">
      {/* Full-bleed grid + animated aurora glows */}
      <div
        aria-hidden
        className="pointer-events-none fixed inset-0 bg-grid-pattern opacity-70"
      />
      <motion.div
        aria-hidden
        animate={{ x: [0, 40, -20, 0], y: [0, 25, -15, 0], scale: [1, 1.08, 0.96, 1] }}
        transition={{ duration: 16, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none fixed -top-48 left-0 h-[540px] w-[60vw] rounded-full bg-emerald-500/12 blur-[130px]"
      />
      <motion.div
        aria-hidden
        animate={{ x: [0, -35, 25, 0], y: [0, -20, 30, 0], scale: [1, 0.94, 1.08, 1] }}
        transition={{ duration: 19, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none fixed -top-32 right-0 h-[480px] w-[52vw] rounded-full bg-cyan-500/12 blur-[130px]"
      />

      {/* Full-width Sticky Navbar */}
      <motion.header
        initial={{ y: -20, opacity: 0 }}
        animate={{ y: 0, opacity: 1 }}
        transition={{ duration: 0.45, ease: "easeOut" }}
        className="sticky top-0 z-40 w-full border-b border-white/10 bg-[#05070b]/85 backdrop-blur-xl"
      >
        <div className="flex h-16 w-full items-center justify-between px-5 sm:px-8 lg:px-12 xl:px-16">
          <Link href="/" className="group flex items-center gap-3">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400/20 to-cyan-400/20 ring-1 ring-emerald-400/40 transition group-hover:scale-105">
              <Layers className="h-4 w-4 text-emerald-300" />
            </span>
            <div className="flex items-center gap-2">
              <span className="text-base font-bold tracking-tight text-white">
                ModelGate
              </span>
              <span className="hidden rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 font-mono text-[10px] font-medium text-emerald-300 sm:inline-block">
                LLM GATEWAY
              </span>
            </div>
          </Link>

          <nav className="hidden items-center gap-8 text-sm font-medium text-slate-400 lg:flex">
            <a href="#portals" className="transition hover:text-white">
              Portals
            </a>
            <a href="#pipeline" className="transition hover:text-white">
              Pipeline
            </a>
            <a href="#features" className="transition hover:text-white">
              Capabilities
            </a>
            <a href="#quickstart" className="transition hover:text-white">
              Quickstart
            </a>
          </nav>

          <div className="flex items-center gap-2 sm:gap-2.5">
            <Link
              href="/usage"
              className="inline-flex items-center gap-1.5 rounded-lg border border-white/15 bg-white/[0.04] px-3 py-2 text-xs font-medium text-slate-200 transition hover:border-white/30 hover:bg-white/10 sm:text-sm"
            >
              <Gauge className="h-3.5 w-3.5 text-amber-300" />
              <span className="hidden sm:inline">Check Usage</span>
              <span className="sm:hidden">Usage</span>
            </Link>
            <Link
              href="/login"
              className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-xs font-medium text-emerald-200 transition hover:border-emerald-400/60 hover:bg-emerald-500/20 sm:text-sm"
            >
              <Lock className="h-3.5 w-3.5" />
              Login
            </Link>
            <Link
              href="/dashboard"
              className="inline-flex items-center gap-1.5 rounded-lg bg-gradient-to-r from-emerald-400 to-cyan-400 px-3.5 py-2 text-xs font-semibold text-slate-950 shadow-lg shadow-emerald-500/20 transition hover:brightness-110 sm:text-sm"
            >
              <LayoutDashboard className="h-3.5 w-3.5" />
              <span className="hidden sm:inline">Dashboard</span>
            </Link>
          </div>
        </div>
      </motion.header>

      <main className="relative z-10 w-full">
        {/* Full-width Hero */}
        <section className="w-full border-b border-white/10 px-5 py-14 sm:px-8 lg:px-12 lg:py-20 xl:px-16">
          <div className="grid w-full items-center gap-10 lg:grid-cols-12 lg:gap-12">
            {/* Left Copy */}
            <div className="lg:col-span-6">
              <motion.div
                variants={fadeUp}
                initial="hidden"
                animate="visible"
                custom={0}
                className="mb-6 inline-flex items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3.5 py-1.5 text-xs font-medium text-emerald-300"
              >
                <Radio className="h-3.5 w-3.5 animate-pulse" />
                Go · Redis · PostgreSQL · Redpanda · ClickHouse
              </motion.div>

              <motion.h1
                variants={fadeUp}
                initial="hidden"
                animate="visible"
                custom={1}
                className="text-4xl font-extrabold tracking-tight text-white sm:text-5xl xl:text-6xl xl:leading-[1.08]"
              >
                One API in front of{" "}
                <span className="bg-gradient-to-r from-emerald-400 via-teal-300 to-cyan-300 bg-clip-text text-transparent">
                  every AI model.
                </span>
              </motion.h1>

              <motion.p
                variants={fadeUp}
                initial="hidden"
                animate="visible"
                custom={2}
                className="mt-6 max-w-2xl text-base leading-relaxed text-slate-400 sm:text-lg"
              >
                Route, cache, rate-limit, fail over, and inspect every token and
                dollar in real time. Drop ModelGate in front of OpenAI, Gemini,
                and Ollama without rewriting your app.
              </motion.p>

              <motion.div
                variants={fadeUp}
                initial="hidden"
                animate="visible"
                custom={3}
                className="mt-8 flex flex-wrap items-center gap-3"
              >
                <Link
                  href="/login"
                  className="group inline-flex items-center gap-2 rounded-xl bg-gradient-to-r from-emerald-400 to-cyan-400 px-5 py-3 text-sm font-semibold text-slate-950 shadow-xl shadow-emerald-500/20 transition hover:scale-[1.02] hover:brightness-110 active:scale-[0.98]"
                >
                  <Lock className="h-4 w-4" />
                  Admin Login
                  <ArrowRight className="h-4 w-4 transition group-hover:translate-x-0.5" />
                </Link>
                <Link
                  href="/dashboard"
                  className="inline-flex items-center gap-2 rounded-xl border border-cyan-500/30 bg-cyan-500/10 px-5 py-3 text-sm font-medium text-cyan-200 transition hover:scale-[1.02] hover:border-cyan-400/60 hover:bg-cyan-500/20 active:scale-[0.98]"
                >
                  <LayoutDashboard className="h-4 w-4" />
                  Admin Dashboard
                </Link>
                <Link
                  href="/usage"
                  className="inline-flex items-center gap-2 rounded-xl border border-white/15 bg-white/[0.04] px-5 py-3 text-sm font-medium text-slate-200 transition hover:scale-[1.02] hover:border-white/30 hover:bg-white/10 active:scale-[0.98]"
                >
                  <Gauge className="h-4 w-4 text-amber-300" />
                  Check My Usage
                </Link>
              </motion.div>

              <motion.div
                variants={fadeUp}
                initial="hidden"
                animate="visible"
                custom={4}
                className="mt-10 grid grid-cols-1 gap-3 border-t border-white/10 pt-7 sm:grid-cols-3"
              >
                <div className="flex items-center gap-2.5 rounded-lg border border-white/5 bg-white/[0.02] px-3 py-2.5 text-xs text-slate-300">
                  <ShieldCheck className="h-4 w-4 shrink-0 text-emerald-400" />
                  <span>SHA-256 Hashed Keys</span>
                </div>
                <div className="flex items-center gap-2.5 rounded-lg border border-white/5 bg-white/[0.02] px-3 py-2.5 text-xs text-slate-300">
                  <Cpu className="h-4 w-4 shrink-0 text-cyan-400" />
                  <span>OpenAI · Gemini · Ollama</span>
                </div>
                <div className="flex items-center gap-2.5 rounded-lg border border-white/5 bg-white/[0.02] px-3 py-2.5 text-xs text-slate-300">
                  <Activity className="h-4 w-4 shrink-0 text-amber-400" />
                  <span>SSE + Circuit Breakers</span>
                </div>
              </motion.div>
            </div>

            {/* Right Interactive Simulator Card */}
            <motion.div
              initial={{ opacity: 0, y: 28, scale: 0.98 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              transition={{ duration: 0.65, delay: 0.2, ease: [0.22, 1, 0.36, 1] }}
              className="lg:col-span-6"
            >
              <div className="relative rounded-2xl bg-gradient-to-br from-emerald-500/30 via-white/10 to-cyan-500/30 p-[1px] shadow-2xl shadow-black/70 animate-border-glow">
                <div className="overflow-hidden rounded-2xl bg-[#0b0f17]">
                  {/* Window Header + Interactive Alias Tabs */}
                  <div className="flex flex-wrap items-center justify-between gap-3 border-b border-white/10 bg-white/[0.03] px-4 py-3">
                    <div className="flex items-center gap-2">
                      <span className="h-2.5 w-2.5 rounded-full bg-rose-500/80" />
                      <span className="h-2.5 w-2.5 rounded-full bg-amber-400/80" />
                      <span className="h-2.5 w-2.5 rounded-full bg-emerald-400/80" />
                      <span className="ml-2 font-mono text-xs text-slate-400">
                        interactive-router.py
                      </span>
                    </div>

                    <div className="flex items-center gap-1 rounded-lg border border-white/10 bg-[#05070b] p-1">
                      {(["smart", "fast", "cheap"] as AliasKey[]).map((alias) => {
                        const isActive = activeAlias === alias;
                        return (
                          <button
                            key={alias}
                            type="button"
                            onClick={() => setActiveAlias(alias)}
                            className={`relative rounded-md px-2.5 py-1 font-mono text-[11px] font-medium transition ${
                              isActive ? "text-slate-950" : "text-slate-400 hover:text-white"
                            }`}
                          >
                            {isActive && (
                              <motion.span
                                layoutId="activeAliasTab"
                                transition={{ type: "spring", stiffness: 420, damping: 32 }}
                                className="absolute inset-0 rounded-md bg-gradient-to-r from-emerald-400 to-cyan-400"
                              />
                            )}
                            <span className="relative z-10">{alias}</span>
                          </button>
                        );
                      })}
                    </div>
                  </div>

                  {/* Animated Code Snippet */}
                  <pre className="overflow-x-auto p-5 font-mono text-xs leading-6 text-slate-300 sm:text-[13px]">
                    <code>
                      <span className="text-slate-500">from</span> openai{" "}
                      <span className="text-slate-500">import</span> OpenAI
                      {"\n\n"}
                      client = OpenAI({"\n"}
                      {"  "}base_url=
                      <span className="text-emerald-300">
                        &quot;http://localhost:8080/v1&quot;
                      </span>
                      ,{"\n"}
                      {"  "}api_key=
                      <span className="text-emerald-300">
                        &quot;mg_live_a8f3...&quot;
                      </span>
                      {"\n"}){"\n\n"}
                      stream = client.chat.completions.create({"\n"}
                      {"  "}model=
                      <span className="text-cyan-300">
                        &quot;{activeAlias}&quot;
                      </span>
                      ,{"\n"}
                      {"  "}messages=[&#123;
                      <span className="text-amber-300">&quot;role&quot;</span>:{" "}
                      <span className="text-amber-300">&quot;user&quot;</span>,{" "}
                      <span className="text-amber-300">&quot;content&quot;</span>
                      :{" "}
                      <span className="text-emerald-300">
                        &quot;{current.prompt}&quot;
                      </span>
                      &#125;],{"\n"}
                      {"  "}stream=<span className="text-cyan-300">True</span>
                      {"\n"})
                    </code>
                  </pre>

                  {/* Animated Packet Beam */}
                  <div className="relative h-[2px] w-full overflow-hidden bg-white/5">
                    <div className="animate-beam-x h-full w-1/4 bg-gradient-to-r from-transparent via-emerald-400 to-transparent" />
                  </div>

                  {/* Live-style Routing & Headers Strip */}
                  <div className="bg-[#080b12] p-5">
                    <div className="mb-3 flex items-center justify-between">
                      <span className="inline-flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                        <Sparkles className="h-3.5 w-3.5 text-emerald-400" />
                        Resolved Fallback Chain
                      </span>
                      <span className="font-mono text-[11px] text-emerald-400">
                        {current.latency}
                      </span>
                    </div>

                    <AnimatePresence mode="wait">
                      <motion.div
                        key={activeAlias}
                        initial={{ opacity: 0, y: 6 }}
                        animate={{ opacity: 1, y: 0 }}
                        exit={{ opacity: 0, y: -6 }}
                        transition={{ duration: 0.2 }}
                      >
                        <div className="flex flex-wrap items-center gap-2 rounded-lg border border-white/10 bg-white/[0.025] px-3 py-2.5 font-mono text-xs">
                          <span className="rounded bg-cyan-500/15 px-1.5 py-0.5 text-[11px] text-cyan-300">
                            {activeAlias}
                          </span>
                          {current.chain.map((m, idx) => (
                            <span key={m} className="flex items-center gap-2">
                              <span className="text-slate-500">→</span>
                              <span
                                className={
                                  idx === 0 ? "text-white font-semibold" : "text-slate-400"
                                }
                              >
                                {m}
                              </span>
                            </span>
                          ))}
                        </div>

                        <div className="mt-3.5 grid grid-cols-2 gap-2 font-mono text-[11px] sm:grid-cols-4">
                          <div className="rounded-lg border border-white/5 bg-white/[0.02] px-2.5 py-2">
                            <div className="text-slate-500">X-Provider</div>
                            <div className="text-emerald-300">{current.provider}</div>
                          </div>
                          <div className="rounded-lg border border-white/5 bg-white/[0.02] px-2.5 py-2">
                            <div className="text-slate-500">X-Cache</div>
                            <div className="text-cyan-300">{current.cache}</div>
                          </div>
                          <div className="rounded-lg border border-white/5 bg-white/[0.02] px-2.5 py-2">
                            <div className="text-slate-500">X-Fallback</div>
                            <div className="text-amber-300">{current.fallback}</div>
                          </div>
                          <div className="rounded-lg border border-white/5 bg-white/[0.02] px-2.5 py-2">
                            <div className="text-slate-500">X-Cost</div>
                            <div className="text-slate-200">{current.cost}</div>
                          </div>
                        </div>
                      </motion.div>
                    </AnimatePresence>
                  </div>
                </div>
              </div>
            </motion.div>
          </div>
        </section>

        {/* Full-width Direct Access Portals */}
        <section
          id="portals"
          className="w-full border-b border-white/10 px-5 py-14 sm:px-8 lg:px-12 xl:px-16"
        >
          <motion.div
            initial={{ opacity: 0, y: 18 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={{ once: true, amount: 0.25 }}
            transition={{ duration: 0.5 }}
            className="mb-8 flex flex-col justify-between gap-2 md:flex-row md:items-end"
          >
            <div>
              <span className="font-mono text-xs uppercase tracking-widest text-emerald-400">
                Direct Access
              </span>
              <h2 className="mt-1 text-2xl font-bold tracking-tight text-white sm:text-3xl">
                Choose your ModelGate workspace
              </h2>
            </div>
            <p className="text-sm text-slate-400">
              Jump straight into admin authentication, live telemetry, or key
              quota lookup.
            </p>
          </motion.div>

          <div className="grid w-full gap-5 md:grid-cols-3">
            {portals.map((portal, i) => {
              const Icon = portal.icon;
              return (
                <motion.div
                  key={portal.href}
                  initial={{ opacity: 0, y: 24 }}
                  whileInView={{ opacity: 1, y: 0 }}
                  viewport={{ once: true, amount: 0.2 }}
                  transition={{ duration: 0.5, delay: i * 0.1 }}
                  whileHover={{ y: -5, scale: 1.01 }}
                >
                  <Link
                    href={portal.href}
                    className={`group flex h-full flex-col justify-between rounded-2xl border bg-gradient-to-br p-6 transition ${portal.accent}`}
                  >
                    <div>
                      <div className="mb-5 flex items-center justify-between">
                        <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-[#05070b]/80 ring-1 ring-white/10 transition group-hover:scale-110">
                          <Icon className={`h-5 w-5 ${portal.iconColor}`} />
                        </div>
                        <span
                          className={`rounded-full border px-2.5 py-0.5 font-mono text-[10px] font-medium ${portal.badgeColor}`}
                        >
                          {portal.badge}
                        </span>
                      </div>
                      <h3 className="text-lg font-semibold text-white">
                        {portal.title}
                      </h3>
                      <p className="mt-2 text-sm leading-relaxed text-slate-300/80">
                        {portal.description}
                      </p>
                    </div>

                    <div className="mt-6 inline-flex items-center gap-1.5 text-sm font-semibold text-white">
                      <span>{portal.cta}</span>
                      <ArrowRight className="h-4 w-4 transition group-hover:translate-x-1.5" />
                    </div>
                  </Link>
                </motion.div>
              );
            })}
          </div>
        </section>

        {/* Full-width Architecture Pipeline */}
        <section
          id="pipeline"
          className="w-full border-b border-white/10 bg-white/[0.015] px-5 py-16 sm:px-8 lg:px-12 xl:px-16"
        >
          <motion.div
            initial={{ opacity: 0, y: 18 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={{ once: true, amount: 0.25 }}
            transition={{ duration: 0.5 }}
            className="mb-8 flex flex-col justify-between gap-3 md:flex-row md:items-end"
          >
            <div>
              <span className="font-mono text-xs uppercase tracking-widest text-emerald-400">
                Request Lifecycle
              </span>
              <h2 className="mt-1 text-2xl font-bold tracking-tight text-white sm:text-3xl">
                Low-overhead hot path, async analytics
              </h2>
            </div>
            <p className="max-w-md text-sm text-slate-400">
              Every request is validated, rate-limited, budgeted, and cached in
              memory/Redis before touching a provider.
            </p>
          </motion.div>

          {/* Animated Signal Rail */}
          <div className="relative mb-6 hidden h-[2px] w-full overflow-hidden rounded-full bg-white/10 lg:block">
            <div className="animate-beam-x h-full w-1/5 bg-gradient-to-r from-transparent via-cyan-400 to-transparent" />
          </div>

          <div className="grid w-full gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {pipelineSteps.map((step, i) => (
              <motion.div
                key={step.num}
                initial={{ opacity: 0, y: 20 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true, amount: 0.2 }}
                transition={{ duration: 0.45, delay: i * 0.08 }}
                whileHover={{ y: -4 }}
                className="group flex flex-col justify-between rounded-2xl border border-white/10 bg-[#0b0f17] p-6 transition hover:border-emerald-500/40"
              >
                <div className="flex items-center justify-between">
                  <span className="font-mono text-xs font-semibold text-emerald-400">
                    {step.num}
                  </span>
                  <span className="rounded-full border border-white/10 bg-white/[0.03] px-2.5 py-0.5 font-mono text-[10px] text-slate-400">
                    {step.detail}
                  </span>
                </div>
                <div className="mt-5">
                  <h3 className="text-base font-semibold text-white">
                    {step.label}
                  </h3>
                  <p className="mt-1 text-xs text-slate-400">{step.sub}</p>
                </div>
              </motion.div>
            ))}
          </div>
        </section>

        {/* Full-width Capabilities Grid */}
        <section
          id="features"
          className="w-full border-b border-white/10 px-5 py-16 sm:px-8 lg:px-12 xl:px-16"
        >
          <motion.div
            initial={{ opacity: 0, y: 18 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={{ once: true, amount: 0.25 }}
            transition={{ duration: 0.5 }}
            className="mb-10 flex flex-col justify-between gap-3 md:flex-row md:items-end"
          >
            <div>
              <span className="font-mono text-xs uppercase tracking-widest text-cyan-400">
                Core Capabilities
              </span>
              <h2 className="mt-1 text-2xl font-bold tracking-tight text-white sm:text-3xl">
                Everything between your app and the model
              </h2>
            </div>
            <p className="max-w-md text-sm text-slate-400">
              Built as a modular Go monolith backed by PostgreSQL, Redis,
              Redpanda, and ClickHouse.
            </p>
          </motion.div>

          <div className="grid w-full gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {features.map((f, i) => {
              const Icon = f.icon;
              return (
                <motion.div
                  key={f.title}
                  initial={{ opacity: 0, y: 22 }}
                  whileInView={{ opacity: 1, y: 0 }}
                  viewport={{ once: true, amount: 0.15 }}
                  transition={{ duration: 0.45, delay: i * 0.06 }}
                  whileHover={{ y: -4 }}
                  className="group flex flex-col justify-between rounded-2xl border border-white/10 bg-[#0b0f17] p-6 transition hover:border-emerald-500/40"
                >
                  <div>
                    <div className="mb-5 flex items-center justify-between">
                      <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-emerald-500/10 ring-1 ring-emerald-500/30 transition group-hover:scale-110">
                        <Icon className="h-5 w-5 text-emerald-400" />
                      </div>
                      <span className="rounded-full border border-white/10 bg-white/[0.03] px-2.5 py-1 font-mono text-[10px] text-slate-400">
                        {f.tag}
                      </span>
                    </div>
                    <h3 className="text-base font-semibold text-white">
                      {f.title}
                    </h3>
                    <p className="mt-2 text-sm leading-relaxed text-slate-400">
                      {f.description}
                    </p>
                  </div>
                </motion.div>
              );
            })}
          </div>
        </section>

        {/* Full-width Quickstart Banner */}
        <section
          id="quickstart"
          className="w-full px-5 py-16 sm:px-8 lg:px-12 xl:px-16"
        >
          <motion.div
            initial={{ opacity: 0, y: 24 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={{ once: true, amount: 0.2 }}
            transition={{ duration: 0.55 }}
            className="grid w-full items-center gap-8 rounded-2xl border border-white/10 bg-gradient-to-br from-[#0d1420] via-[#0b0f17] to-[#091214] p-8 lg:grid-cols-12 lg:p-10"
          >
            <div className="lg:col-span-7">
              <h2 className="text-2xl font-bold tracking-tight text-white sm:text-3xl">
                Ready to inspect live traffic?
              </h2>
              <p className="mt-3 max-w-2xl text-sm leading-relaxed text-slate-400 sm:text-base">
                Sign in to the Admin Console to manage ModelGate keys, monitor
                provider health, and search ClickHouse logs—or paste an{" "}
                <code className="text-emerald-300">mg_live_</code> key on the
                public usage page to check remaining limits.
              </p>
              <div className="mt-6 flex flex-wrap gap-3">
                <Link
                  href="/login"
                  className="inline-flex items-center gap-2 rounded-xl bg-gradient-to-r from-emerald-400 to-cyan-400 px-5 py-2.5 text-sm font-semibold text-slate-950 transition hover:brightness-110"
                >
                  Admin Login
                  <ArrowRight className="h-4 w-4" />
                </Link>
                <Link
                  href="/dashboard"
                  className="rounded-xl border border-cyan-500/30 bg-cyan-500/10 px-5 py-2.5 text-sm font-medium text-cyan-200 transition hover:bg-cyan-500/20"
                >
                  Admin Dashboard
                </Link>
                <Link
                  href="/usage"
                  className="rounded-xl border border-white/15 bg-white/[0.04] px-5 py-2.5 text-sm font-medium text-slate-200 transition hover:bg-white/10"
                >
                  Check My Usage
                </Link>
              </div>
            </div>

            <div className="lg:col-span-5">
              <div className="rounded-xl border border-white/10 bg-[#05070b] p-4 font-mono text-xs text-slate-300">
                <div className="mb-2 text-[11px] uppercase tracking-wider text-slate-500">
                  Local Stack Quickstart
                </div>
                <div className="space-y-1.5 leading-6">
                  <div>
                    <span className="text-emerald-400">$</span> docker-compose
                    up -d
                  </div>
                  <div>
                    <span className="text-emerald-400">$</span> make run
                    <span className="text-slate-500"> # gateway :8080</span>
                  </div>
                  <div>
                    <span className="text-emerald-400">$</span> make run-admin
                    <span className="text-slate-500"> # admin :8081</span>
                  </div>
                  <div>
                    <span className="text-emerald-400">$</span> make
                    run-ingestor
                    <span className="text-slate-500"> # kafka → clickhouse</span>
                  </div>
                </div>
              </div>
            </div>
          </motion.div>
        </section>
      </main>

      {/* Full-width Footer */}
      <footer className="w-full border-t border-white/10 py-8">
        <div className="flex w-full flex-col items-center justify-between gap-4 px-5 text-xs text-slate-500 sm:flex-row sm:px-8 lg:px-12 xl:px-16">
          <span>ModelGate — OpenAI-Compatible LLM Gateway & Observability</span>
          <div className="flex items-center gap-6">
            <Link href="/login" className="transition hover:text-slate-200">
              Login
            </Link>
            <Link href="/dashboard" className="transition hover:text-slate-200">
              Dashboard
            </Link>
            <Link href="/usage" className="transition hover:text-slate-200">
              Usage
            </Link>
            <a
              href="https://github.com/irronman216/modelgate"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 transition hover:text-slate-200"
            >
              GitHub
              <ArrowUpRight className="h-3 w-3" />
            </a>
          </div>
        </div>
      </footer>
    </div>
  );
}
