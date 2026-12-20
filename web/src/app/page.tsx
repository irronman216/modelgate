import Link from "next/link";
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
    accent: "from-emerald-400/20 to-emerald-500/5 border-emerald-500/30 hover:border-emerald-400/60",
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
    accent: "from-cyan-400/20 to-cyan-500/5 border-cyan-500/30 hover:border-cyan-400/60",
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
    accent: "from-amber-400/20 to-amber-500/5 border-amber-500/30 hover:border-amber-400/60",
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

const routingPreview = [
  { alias: "smart", primary: "gpt-4o", fallback: "gemini-2.5-pro", state: "closed" },
  { alias: "fast", primary: "gpt-4o-mini", fallback: "gemini-2.5-flash", state: "closed" },
  { alias: "cheap", primary: "llama3.2", fallback: "gemini-2.5-flash", state: "local" },
];

export default function LandingPage() {
  return (
    <div className="relative min-h-screen w-full overflow-x-hidden bg-[#05070b] text-[#e6edf7]">
      {/* Full-bleed grid + dual ambient glows */}
      <div
        aria-hidden
        className="pointer-events-none fixed inset-0 bg-grid-pattern opacity-70"
      />
      <div
        aria-hidden
        className="pointer-events-none fixed -top-48 left-0 h-[520px] w-[60vw] rounded-full bg-emerald-500/10 blur-[120px]"
      />
      <div
        aria-hidden
        className="pointer-events-none fixed -top-32 right-0 h-[460px] w-[50vw] rounded-full bg-cyan-500/10 blur-[120px]"
      />

      {/* Full-width Sticky Navbar */}
      <header className="sticky top-0 z-40 w-full border-b border-white/10 bg-[#05070b]/85 backdrop-blur-xl">
        <div className="flex h-16 w-full items-center justify-between px-5 sm:px-8 lg:px-12 xl:px-16">
          <Link href="/" className="flex items-center gap-3">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400/20 to-cyan-400/20 ring-1 ring-emerald-400/40">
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
      </header>

      <main className="relative z-10 w-full">
        {/* Full-width Hero */}
        <section className="w-full border-b border-white/10 px-5 py-14 sm:px-8 lg:px-12 lg:py-20 xl:px-16">
          <div className="grid w-full items-center gap-10 lg:grid-cols-12 lg:gap-12">
            {/* Left Copy */}
            <div className="lg:col-span-6">
              <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3.5 py-1.5 text-xs font-medium text-emerald-300">
                <Radio className="h-3.5 w-3.5 animate-pulse" />
                Go · Redis · PostgreSQL · Redpanda · ClickHouse
              </div>

              <h1 className="text-4xl font-extrabold tracking-tight text-white sm:text-5xl xl:text-6xl xl:leading-[1.08]">
                One API in front of{" "}
                <span className="bg-gradient-to-r from-emerald-400 via-teal-300 to-cyan-300 bg-clip-text text-transparent">
                  every AI model.
                </span>
              </h1>

              <p className="mt-6 max-w-2xl text-base leading-relaxed text-slate-400 sm:text-lg">
                Route, cache, rate-limit, fail over, and inspect every token and
                dollar in real time. Drop ModelGate in front of OpenAI, Gemini,
                and Ollama without rewriting your app.
              </p>

              <div className="mt-8 flex flex-wrap items-center gap-3">
                <Link
                  href="/login"
                  className="inline-flex items-center gap-2 rounded-xl bg-gradient-to-r from-emerald-400 to-cyan-400 px-5 py-3 text-sm font-semibold text-slate-950 shadow-xl shadow-emerald-500/20 transition hover:brightness-110"
                >
                  <Lock className="h-4 w-4" />
                  Admin Login
                  <ArrowRight className="h-4 w-4" />
                </Link>
                <Link
                  href="/dashboard"
                  className="inline-flex items-center gap-2 rounded-xl border border-cyan-500/30 bg-cyan-500/10 px-5 py-3 text-sm font-medium text-cyan-200 transition hover:border-cyan-400/60 hover:bg-cyan-500/20"
                >
                  <LayoutDashboard className="h-4 w-4" />
                  Admin Dashboard
                </Link>
                <Link
                  href="/usage"
                  className="inline-flex items-center gap-2 rounded-xl border border-white/15 bg-white/[0.04] px-5 py-3 text-sm font-medium text-slate-200 transition hover:border-white/30 hover:bg-white/10"
                >
                  <Gauge className="h-4 w-4 text-amber-300" />
                  Check My Usage
                </Link>
              </div>

              {/* Trust Badges */}
              <div className="mt-10 grid grid-cols-1 gap-3 border-t border-white/10 pt-7 sm:grid-cols-3">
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
              </div>
            </div>

            {/* Right Creative Control Panel */}
            <div className="lg:col-span-6">
              <div className="overflow-hidden rounded-2xl border border-white/15 bg-[#0b0f17] shadow-2xl shadow-black/60">
                <div className="flex items-center justify-between border-b border-white/10 bg-white/[0.03] px-4 py-3">
                  <div className="flex items-center gap-2">
                    <span className="h-2.5 w-2.5 rounded-full bg-rose-500/80" />
                    <span className="h-2.5 w-2.5 rounded-full bg-amber-400/80" />
                    <span className="h-2.5 w-2.5 rounded-full bg-emerald-400/80" />
                    <span className="ml-2 font-mono text-xs text-slate-400">
                      gateway-sdk.py
                    </span>
                  </div>
                  <span className="inline-flex items-center gap-1 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 font-mono text-[11px] text-emerald-300">
                    <Sparkles className="h-3 w-3" />
                    2-line switch
                  </span>
                </div>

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
                    <span className="text-cyan-300">&quot;smart&quot;</span>,
                    {"\n"}
                    {"  "}messages=[&#123;
                    <span className="text-amber-300">&quot;role&quot;</span>:{" "}
                    <span className="text-amber-300">&quot;user&quot;</span>,{" "}
                    <span className="text-amber-300">&quot;content&quot;</span>
                    :{" "}
                    <span className="text-emerald-300">
                      &quot;Summarize logs&quot;
                    </span>
                    &#125;],{"\n"}
                    {"  "}stream=<span className="text-cyan-300">True</span>
                    {"\n"})
                  </code>
                </pre>

                <div className="border-t border-white/10 bg-[#080b12] p-5">
                  <div className="mb-3 flex items-center justify-between">
                    <span className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                      Active Alias Chains
                    </span>
                    <span className="font-mono text-[11px] text-emerald-400">
                      circuit: healthy
                    </span>
                  </div>
                  <div className="space-y-2">
                    {routingPreview.map((r) => (
                      <div
                        key={r.alias}
                        className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-white/5 bg-white/[0.025] px-3 py-2 font-mono text-xs"
                      >
                        <div className="flex items-center gap-2">
                          <span className="rounded bg-cyan-500/15 px-1.5 py-0.5 text-[11px] text-cyan-300">
                            {r.alias}
                          </span>
                          <span className="text-slate-400">→</span>
                          <span className="text-white">{r.primary}</span>
                          <span className="text-slate-500">→</span>
                          <span className="text-slate-400">{r.fallback}</span>
                        </div>
                        <span className="text-[11px] text-emerald-400">
                          {r.state}
                        </span>
                      </div>
                    ))}
                  </div>

                  <div className="mt-4 grid grid-cols-2 gap-2 font-mono text-[11px] sm:grid-cols-4">
                    <div className="rounded-lg border border-white/5 bg-white/[0.02] px-2.5 py-2">
                      <div className="text-slate-500">X-Provider</div>
                      <div className="text-emerald-300">gemini</div>
                    </div>
                    <div className="rounded-lg border border-white/5 bg-white/[0.02] px-2.5 py-2">
                      <div className="text-slate-500">X-Cache</div>
                      <div className="text-cyan-300">HIT</div>
                    </div>
                    <div className="rounded-lg border border-white/5 bg-white/[0.02] px-2.5 py-2">
                      <div className="text-slate-500">X-Fallback</div>
                      <div className="text-amber-300">true</div>
                    </div>
                    <div className="rounded-lg border border-white/5 bg-white/[0.02] px-2.5 py-2">
                      <div className="text-slate-500">X-Cost</div>
                      <div className="text-slate-200">$0.000000</div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Full-width Direct Access Portals */}
        <section
          id="portals"
          className="w-full border-b border-white/10 px-5 py-14 sm:px-8 lg:px-12 xl:px-16"
        >
          <div className="mb-8 flex flex-col justify-between gap-2 md:flex-row md:items-end">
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
          </div>

          <div className="grid w-full gap-5 md:grid-cols-3">
            {portals.map((portal) => {
              const Icon = portal.icon;
              return (
                <Link
                  key={portal.href}
                  href={portal.href}
                  className={`group flex flex-col justify-between rounded-2xl border bg-gradient-to-br p-6 transition hover:-translate-y-0.5 ${portal.accent}`}
                >
                  <div>
                    <div className="mb-5 flex items-center justify-between">
                      <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-[#05070b]/80 ring-1 ring-white/10">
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
                    <ArrowRight className="h-4 w-4 transition group-hover:translate-x-1" />
                  </div>
                </Link>
              );
            })}
          </div>
        </section>

        {/* Full-width Architecture Pipeline */}
        <section
          id="pipeline"
          className="w-full border-b border-white/10 bg-white/[0.015] px-5 py-16 sm:px-8 lg:px-12 xl:px-16"
        >
          <div className="mb-8 flex flex-col justify-between gap-3 md:flex-row md:items-end">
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
          </div>

          <div className="grid w-full gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {pipelineSteps.map((step) => (
              <div
                key={step.num}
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
              </div>
            ))}
          </div>
        </section>

        {/* Full-width Capabilities Grid */}
        <section
          id="features"
          className="w-full border-b border-white/10 px-5 py-16 sm:px-8 lg:px-12 xl:px-16"
        >
          <div className="mb-10 flex flex-col justify-between gap-3 md:flex-row md:items-end">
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
          </div>

          <div className="grid w-full gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {features.map((f) => {
              const Icon = f.icon;
              return (
                <div
                  key={f.title}
                  className="group flex flex-col justify-between rounded-2xl border border-white/10 bg-[#0b0f17] p-6 transition hover:-translate-y-0.5 hover:border-emerald-500/40"
                >
                  <div>
                    <div className="mb-5 flex items-center justify-between">
                      <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-emerald-500/10 ring-1 ring-emerald-500/30">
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
                </div>
              );
            })}
          </div>
        </section>

        {/* Full-width Quickstart Banner */}
        <section
          id="quickstart"
          className="w-full px-5 py-16 sm:px-8 lg:px-12 xl:px-16"
        >
          <div className="grid w-full items-center gap-8 rounded-2xl border border-white/10 bg-gradient-to-br from-[#0d1420] via-[#0b0f17] to-[#091214] p-8 lg:grid-cols-12 lg:p-10">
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
          </div>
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
