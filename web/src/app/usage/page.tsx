"use client";

import { FormEvent, useState } from "react";
import Link from "next/link";
import { motion, AnimatePresence } from "framer-motion";
import {
  ArrowLeft,
  Calendar,
  Clock,
  DollarSign,
  Eye,
  EyeOff,
  Gauge,
  KeyRound,
  Layers,
  LayoutDashboard,
  Lock,
  Search,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import { AnimatedNumber, SpotlightCard } from "@/components/MotionPrimitives";

const GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8080";

interface UsageSummary {
  key_name: string;
  requests_this_minute: number;
  rate_limit_per_minute: number;
  spent_today_usd: number;
  daily_budget_usd: number;
  remaining_today_usd: number;
  spent_this_month_usd: number;
  monthly_budget_usd: number;
  resets_at: string;
}

export default function UsagePage() {
  const [apiKey, setApiKey] = useState("");
  const [showKey, setShowKey] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [usage, setUsage] = useState<UsageSummary | null>(null);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const trimmed = apiKey.trim();
    if (!trimmed) return;

    setLoading(true);
    setError(null);

    try {
      const res = await fetch(`${GATEWAY_URL}/v1/usage`, {
        headers: {
          Authorization: `Bearer ${trimmed}`,
        },
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        setUsage(null);
        setError(
          data?.error?.message ??
            `Unable to fetch usage (HTTP ${res.status}). Check your mg_live_ key.`
        );
        return;
      }
      setUsage(data as UsageSummary);
    } catch {
      setUsage(null);
      setError(
        `Cannot reach Gateway at ${GATEWAY_URL}. Make sure "make run" is running.`
      );
    } finally {
      setLoading(false);
    }
  }

  const rpmPct =
    usage && usage.rate_limit_per_minute > 0
      ? Math.min(
          (usage.requests_this_minute / usage.rate_limit_per_minute) * 100,
          100
        )
      : 0;

  const dailyPct =
    usage && usage.daily_budget_usd > 0
      ? Math.min((usage.spent_today_usd / usage.daily_budget_usd) * 100, 100)
      : 0;

  const monthlyPct =
    usage && usage.monthly_budget_usd > 0
      ? Math.min(
          (usage.spent_this_month_usd / usage.monthly_budget_usd) * 100,
          100
        )
      : 0;

  return (
    <div className="relative flex min-h-screen w-full flex-col overflow-x-hidden bg-[#05070b] text-[#e6edf7]">
      <div
        aria-hidden
        className="pointer-events-none fixed inset-0 bg-grid-pattern opacity-65"
      />
      <motion.div
        aria-hidden
        animate={{ x: [0, 35, -20, 0], y: [0, 20, -10, 0] }}
        transition={{ duration: 16, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none fixed -top-40 left-0 h-[460px] w-[55vw] rounded-full bg-amber-500/10 blur-[130px]"
      />
      <motion.div
        aria-hidden
        animate={{ x: [0, -30, 20, 0], y: [0, -20, 15, 0] }}
        transition={{ duration: 18, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none fixed bottom-0 right-0 h-[440px] w-[48vw] rounded-full bg-emerald-500/10 blur-[130px]"
      />

      {/* Top Navbar */}
      <header className="relative z-10 w-full border-b border-white/10 bg-[#05070b]/85 backdrop-blur-xl">
        <div className="flex h-16 w-full items-center justify-between px-5 sm:px-8 lg:px-12 xl:px-16">
          <Link href="/" className="group flex items-center gap-3">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400/20 to-cyan-400/20 ring-1 ring-emerald-400/40 transition group-hover:scale-105">
              <Layers className="h-4 w-4 text-emerald-300" />
            </span>
            <span className="text-base font-bold tracking-tight text-white">
              ModelGate
            </span>
          </Link>

          <div className="flex items-center gap-2.5 text-xs sm:text-sm">
            <Link
              href="/login"
              className="inline-flex items-center gap-1.5 rounded-lg border border-white/15 bg-white/[0.04] px-3 py-2 text-slate-200 transition hover:bg-white/10"
            >
              <Lock className="h-3.5 w-3.5" />
              Admin Login
            </Link>
            <Link
              href="/dashboard"
              className="inline-flex items-center gap-1.5 rounded-lg bg-gradient-to-r from-emerald-400 to-cyan-400 px-3.5 py-2 font-semibold text-slate-950 transition hover:brightness-110"
            >
              <LayoutDashboard className="h-3.5 w-3.5" />
              Dashboard
            </Link>
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 rounded-lg border border-white/10 px-3 py-2 text-slate-400 transition hover:text-white"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Home
            </Link>
          </div>
        </div>
      </header>

      <main className="relative z-10 flex w-full flex-1 flex-col px-5 py-12 sm:px-8 lg:px-12 xl:px-16">
        {/* Header & Key Input */}
        <motion.div
          initial={{ opacity: 0, y: 18 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.5 }}
          className="mx-auto w-full max-w-4xl text-center"
        >
          <div className="inline-flex items-center gap-2 rounded-full border border-amber-500/30 bg-amber-500/10 px-3.5 py-1 text-xs font-medium text-amber-300">
            <Sparkles className="h-3.5 w-3.5" />
            Self-Service Key Quota · GET /v1/usage
          </div>

          <h1 className="mt-4 text-3xl font-extrabold tracking-tight text-white sm:text-5xl">
            Check Your{" "}
            <span className="bg-gradient-to-r from-amber-300 via-emerald-300 to-cyan-300 bg-clip-text text-transparent">
              ModelGate Usage
            </span>
          </h1>
          <p className="mx-auto mt-3 max-w-2xl text-sm leading-relaxed text-slate-400 sm:text-base">
            Paste your <code className="text-emerald-300">mg_live_</code> key to
            inspect live rate-limit headroom, daily and monthly spend, and
            budget reset time—scoped strictly to your key.
          </p>

          <form
            onSubmit={handleSubmit}
            className="mx-auto mt-8 flex max-w-2xl flex-col gap-3 sm:flex-row"
          >
            <div className="relative flex-1">
              <KeyRound className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-500" />
              <input
                type={showKey ? "text" : "password"}
                required
                value={apiKey}
                onChange={(e) => setApiKey(e.target.value)}
                placeholder="Paste mg_live_... key"
                className="w-full rounded-xl border border-white/15 bg-[#0b0f17] py-3.5 pl-10 pr-11 font-mono text-sm text-white placeholder-slate-500 outline-none transition focus:border-emerald-400/60 focus:ring-2 focus:ring-emerald-400/20"
              />
              <button
                type="button"
                onClick={() => setShowKey((v) => !v)}
                className="absolute right-3 top-1/2 -translate-y-1/2 rounded p-1 text-slate-400 hover:text-white"
              >
                {showKey ? (
                  <EyeOff className="h-4 w-4" />
                ) : (
                  <Eye className="h-4 w-4" />
                )}
              </button>
            </div>

            <motion.button
              type="submit"
              disabled={loading}
              whileHover={{ scale: 1.02 }}
              whileTap={{ scale: 0.98 }}
              className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-400 to-cyan-400 px-6 py-3.5 text-sm font-semibold text-slate-950 shadow-lg shadow-emerald-500/20 transition hover:brightness-110 disabled:opacity-60"
            >
              <Search className="h-4 w-4" />
              {loading ? "Checking..." : "Check Usage"}
            </motion.button>
          </form>

          <AnimatePresence>
            {error && (
              <motion.div
                initial={{ opacity: 0, y: -8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -8 }}
                className="mx-auto mt-5 max-w-2xl rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200"
              >
                {error}
              </motion.div>
            )}
          </AnimatePresence>
        </motion.div>

        {/* Usage Results Grid */}
        <AnimatePresence mode="wait">
          {usage && (
            <motion.div
              key={usage.key_name}
              initial={{ opacity: 0, y: 20, filter: "blur(6px)" }}
              animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
              exit={{ opacity: 0, y: -12 }}
              transition={{ duration: 0.4 }}
              className="mx-auto mt-12 w-full max-w-5xl space-y-6"
            >
              <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-emerald-500/30 bg-emerald-500/10 px-6 py-4">
                <div className="flex items-center gap-3">
                  <ShieldCheck className="h-5 w-5 text-emerald-300" />
                  <div>
                    <div className="text-xs text-emerald-200/80">
                      Authenticated Key
                    </div>
                    <div className="text-base font-bold text-white">
                      {usage.key_name}
                    </div>
                  </div>
                </div>
                <div className="inline-flex items-center gap-2 font-mono text-xs text-slate-300">
                  <Clock className="h-3.5 w-3.5 text-cyan-300" />
                  Resets at: {new Date(usage.resets_at).toLocaleString()}
                </div>
              </div>

              <div className="grid gap-5 md:grid-cols-3">
                {/* Rate Limit Card */}
                <SpotlightCard
                  spotlightColor="rgba(251, 191, 36, 0.16)"
                  className="rounded-2xl border border-white/10 bg-[#0b0f17] p-6"
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-slate-400">
                      Rate Limit (RPM)
                    </span>
                    <Gauge className="h-4 w-4 text-amber-300" />
                  </div>
                  <div className="mt-3 font-mono text-3xl font-bold text-white">
                    <AnimatedNumber value={usage.requests_this_minute} />{" "}
                    <span className="text-base font-normal text-slate-500">
                      / {usage.rate_limit_per_minute}
                    </span>
                  </div>
                  <div className="mt-4 h-2 w-full overflow-hidden rounded-full bg-white/10">
                    <motion.div
                      initial={{ width: 0 }}
                      animate={{ width: `${rpmPct}%` }}
                      transition={{ type: "spring", stiffness: 120, damping: 20 }}
                      className="h-full rounded-full bg-gradient-to-r from-amber-400 to-emerald-400"
                    />
                  </div>
                  <div className="mt-2 text-[11px] text-slate-500">
                    Requests used in current minute bucket
                  </div>
                </SpotlightCard>

                {/* Daily Budget Card */}
                <SpotlightCard
                  spotlightColor="rgba(52, 211, 153, 0.16)"
                  className="rounded-2xl border border-white/10 bg-[#0b0f17] p-6"
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-slate-400">
                      Daily Budget
                    </span>
                    <DollarSign className="h-4 w-4 text-emerald-300" />
                  </div>
                  <div className="mt-3 font-mono text-3xl font-bold text-white">
                    <AnimatedNumber
                      value={usage.spent_today_usd}
                      decimals={4}
                      prefix="$"
                    />{" "}
                    <span className="text-base font-normal text-slate-500">
                      / ${usage.daily_budget_usd.toFixed(2)}
                    </span>
                  </div>
                  <div className="mt-4 h-2 w-full overflow-hidden rounded-full bg-white/10">
                    <motion.div
                      initial={{ width: 0 }}
                      animate={{ width: `${dailyPct}%` }}
                      transition={{ type: "spring", stiffness: 120, damping: 20 }}
                      className="h-full rounded-full bg-gradient-to-r from-emerald-400 to-cyan-400"
                    />
                  </div>
                  <div className="mt-2 font-mono text-[11px] text-emerald-300">
                    Remaining today: ${usage.remaining_today_usd.toFixed(4)}
                  </div>
                </SpotlightCard>

                {/* Monthly Budget Card */}
                <SpotlightCard
                  spotlightColor="rgba(34, 211, 238, 0.16)"
                  className="rounded-2xl border border-white/10 bg-[#0b0f17] p-6"
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-slate-400">
                      Monthly Budget
                    </span>
                    <Calendar className="h-4 w-4 text-cyan-300" />
                  </div>
                  <div className="mt-3 font-mono text-3xl font-bold text-white">
                    <AnimatedNumber
                      value={usage.spent_this_month_usd}
                      decimals={4}
                      prefix="$"
                    />{" "}
                    <span className="text-base font-normal text-slate-500">
                      / ${usage.monthly_budget_usd.toFixed(2)}
                    </span>
                  </div>
                  <div className="mt-4 h-2 w-full overflow-hidden rounded-full bg-white/10">
                    <motion.div
                      initial={{ width: 0 }}
                      animate={{ width: `${monthlyPct}%` }}
                      transition={{ type: "spring", stiffness: 120, damping: 20 }}
                      className="h-full rounded-full bg-gradient-to-r from-cyan-400 to-emerald-400"
                    />
                  </div>
                  <div className="mt-2 text-[11px] text-slate-500">
                    Monthly cumulative spend across all models
                  </div>
                </SpotlightCard>
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </main>
    </div>
  );
}
