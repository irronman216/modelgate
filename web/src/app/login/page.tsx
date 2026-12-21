"use client";

import { useState, FormEvent } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { motion, AnimatePresence } from "framer-motion";
import {
  Activity,
  ArrowLeft,
  ArrowRight,
  Eye,
  EyeOff,
  KeyRound,
  Layers,
  Lock,
  Mail,
  Radio,
  ShieldCheck,
  Sparkles,
} from "lucide-react";

const ADMIN_API_URL =
  process.env.NEXT_PUBLIC_ADMIN_API_URL ?? "http://localhost:8081";

const controlPlaneNodes = [
  { name: "Admin API", port: ":8081", status: "JWT Ready" },
  { name: "ClickHouse", port: ":8123", status: "Logs & Rollups" },
  { name: "PostgreSQL", port: ":5432", status: "Hashed Keys" },
];

export default function LoginPage() {
  const router = useRouter();
  const [email, setEmail] = useState("admin@modelgate.local");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setLoading(true);

    try {
      const res = await fetch(`${ADMIN_API_URL}/admin/auth/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email: email.trim(), password }),
      });

      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        setError(data?.error?.message ?? "Invalid email or password");
        return;
      }

      localStorage.setItem("modelgate_admin_token", data.token);
      localStorage.setItem("modelgate_admin_user", JSON.stringify(data.user));
      router.push("/dashboard");
    } catch {
      setError(
        `Unable to reach Admin API at ${ADMIN_API_URL}. Make sure "make run-admin" is running.`
      );
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="relative flex min-h-screen w-full flex-col overflow-x-hidden bg-[#05070b] text-[#e6edf7]">
      {/* Grid + animated ambient aurora */}
      <div
        aria-hidden
        className="pointer-events-none fixed inset-0 bg-grid-pattern opacity-70"
      />
      <motion.div
        aria-hidden
        animate={{ x: [0, 35, -20, 0], y: [0, 20, -15, 0], scale: [1, 1.08, 0.96, 1] }}
        transition={{ duration: 16, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none fixed -top-40 left-0 h-[480px] w-[55vw] rounded-full bg-emerald-500/12 blur-[130px]"
      />
      <motion.div
        aria-hidden
        animate={{ x: [0, -30, 20, 0], y: [0, -25, 15, 0], scale: [1, 0.95, 1.06, 1] }}
        transition={{ duration: 18, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none fixed bottom-0 right-0 h-[440px] w-[48vw] rounded-full bg-cyan-500/12 blur-[130px]"
      />

      {/* Top Bar */}
      <motion.header
        initial={{ y: -16, opacity: 0 }}
        animate={{ y: 0, opacity: 1 }}
        transition={{ duration: 0.4 }}
        className="relative z-10 w-full border-b border-white/10 bg-[#05070b]/85 backdrop-blur-xl"
      >
        <div className="flex h-16 w-full items-center justify-between px-5 sm:px-8 lg:px-12 xl:px-16">
          <Link href="/" className="group flex items-center gap-3">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400/20 to-cyan-400/20 ring-1 ring-emerald-400/40 transition group-hover:scale-105">
              <Layers className="h-4 w-4 text-emerald-300" />
            </span>
            <span className="text-base font-bold tracking-tight text-white">
              ModelGate
            </span>
          </Link>

          <div className="flex items-center gap-3 text-xs sm:text-sm">
            <Link
              href="/usage"
              className="rounded-lg border border-white/10 bg-white/[0.03] px-3 py-2 text-slate-300 transition hover:bg-white/10 hover:text-white"
            >
              Check My Usage
            </Link>
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 rounded-lg border border-white/15 bg-white/[0.04] px-3.5 py-2 font-medium text-slate-200 transition hover:bg-white/10"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Back Home
            </Link>
          </div>
        </div>
      </motion.header>

      {/* Main Split Content */}
      <main className="relative z-10 grid w-full flex-1 items-center gap-12 px-5 py-12 sm:px-8 lg:grid-cols-12 lg:px-12 xl:px-16">
        {/* Left Animated Control Plane Showcase */}
        <div className="hidden lg:col-span-6 lg:block">
          <motion.div
            initial={{ opacity: 0, y: 18 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.5 }}
            className="inline-flex items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3.5 py-1.5 text-xs font-medium text-emerald-300"
          >
            <Radio className="h-3.5 w-3.5 animate-pulse" />
            Admin Control Plane · HS256 JWT
          </motion.div>

          <motion.h1
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.55, delay: 0.08 }}
            className="mt-5 text-4xl font-extrabold tracking-tight text-white xl:text-5xl xl:leading-[1.1]"
          >
            Manage keys, routing, and{" "}
            <span className="bg-gradient-to-r from-emerald-400 to-cyan-300 bg-clip-text text-transparent">
              live ClickHouse logs.
            </span>
          </motion.h1>

          <motion.p
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.55, delay: 0.16 }}
            className="mt-4 max-w-xl text-base leading-relaxed text-slate-400"
          >
            Authenticate to issue scoped{" "}
            <code className="text-emerald-300">mg_live_</code> keys, monitor
            circuit breakers, and inspect real-time gateway telemetry.
          </motion.p>

          {/* Animated Control Plane Node Cards */}
          <motion.div
            initial={{ opacity: 0, y: 22 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.6, delay: 0.24 }}
            className="mt-8 max-w-xl overflow-hidden rounded-2xl border border-white/10 bg-[#0b0f17]/90 shadow-xl"
          >
            <div className="flex items-center justify-between border-b border-white/10 px-4 py-3">
              <span className="inline-flex items-center gap-2 font-mono text-xs text-slate-300">
                <Activity className="h-3.5 w-3.5 text-emerald-400" />
                Control Plane Services
              </span>
              <span className="inline-flex items-center gap-1.5 font-mono text-[11px] text-emerald-400">
                <span className="h-2 w-2 rounded-full bg-emerald-400 animate-ping" />
                online
              </span>
            </div>

            <div className="relative h-[2px] w-full overflow-hidden bg-white/5">
              <div className="animate-beam-x h-full w-1/3 bg-gradient-to-r from-transparent via-cyan-400 to-transparent" />
            </div>

            <div className="grid grid-cols-3 divide-x divide-white/10 p-4">
              {controlPlaneNodes.map((node, i) => (
                <motion.div
                  key={node.name}
                  initial={{ opacity: 0, y: 10 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ delay: 0.32 + i * 0.08 }}
                  className="px-3 first:pl-1"
                >
                  <div className="text-xs font-semibold text-white">
                    {node.name}
                  </div>
                  <div className="mt-1 font-mono text-[11px] text-cyan-300">
                    {node.port}
                  </div>
                  <div className="mt-0.5 text-[11px] text-slate-400">
                    {node.status}
                  </div>
                </motion.div>
              ))}
            </div>
          </motion.div>
        </div>

        {/* Right Animated Login Card */}
        <motion.div
          initial={{ opacity: 0, y: 28, scale: 0.97 }}
          animate={{ opacity: 1, y: 0, scale: 1 }}
          transition={{ duration: 0.6, delay: 0.12, ease: [0.22, 1, 0.36, 1] }}
          className="mx-auto w-full max-w-md lg:col-span-6 lg:max-w-lg"
        >
          <div className="relative rounded-2xl bg-gradient-to-br from-emerald-500/35 via-white/10 to-cyan-500/35 p-[1px] shadow-2xl shadow-black/70 animate-border-glow">
            <div className="overflow-hidden rounded-2xl bg-[#0b0f17] p-7 sm:p-9">
              <div className="mb-6 flex items-start justify-between">
                <div>
                  <div className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 font-mono text-[10px] text-emerald-300">
                    <Sparkles className="h-3 w-3" />
                    SECURE SESSION
                  </div>
                  <h2 className="mt-3 text-2xl font-bold tracking-tight text-white">
                    Admin Sign In
                  </h2>
                  <p className="mt-1 text-sm text-slate-400">
                    Authenticate against the ModelGate Admin API.
                  </p>
                </div>
                <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-emerald-500/10 ring-1 ring-emerald-500/30">
                  <ShieldCheck className="h-5 w-5 text-emerald-400" />
                </div>
              </div>

              <AnimatePresence>
                {error && (
                  <motion.div
                    initial={{ opacity: 0, height: 0, y: -8 }}
                    animate={{ opacity: 1, height: "auto", y: 0 }}
                    exit={{ opacity: 0, height: 0, y: -8 }}
                    className="mb-5 overflow-hidden rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs leading-relaxed text-rose-200"
                  >
                    {error}
                  </motion.div>
                )}
              </AnimatePresence>

              <form onSubmit={handleSubmit} className="space-y-5">
                <div>
                  <label
                    htmlFor="email"
                    className="mb-2 block text-xs font-medium uppercase tracking-wider text-slate-400"
                  >
                    Admin Email
                  </label>
                  <div className="group relative">
                    <Mail className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-500 transition group-focus-within:text-emerald-400" />
                    <input
                      id="email"
                      type="email"
                      required
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      placeholder="admin@modelgate.local"
                      className="w-full rounded-xl border border-white/10 bg-[#05070b] py-3 pl-10 pr-4 text-sm text-white placeholder-slate-500 outline-none transition focus:border-emerald-400/60 focus:ring-2 focus:ring-emerald-400/20"
                    />
                  </div>
                </div>

                <div>
                  <label
                    htmlFor="password"
                    className="mb-2 block text-xs font-medium uppercase tracking-wider text-slate-400"
                  >
                    Password
                  </label>
                  <div className="group relative">
                    <Lock className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-500 transition group-focus-within:text-emerald-400" />
                    <input
                      id="password"
                      type={showPassword ? "text" : "password"}
                      required
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder="Enter admin password"
                      className="w-full rounded-xl border border-white/10 bg-[#05070b] py-3 pl-10 pr-11 text-sm text-white placeholder-slate-500 outline-none transition focus:border-emerald-400/60 focus:ring-2 focus:ring-emerald-400/20"
                    />
                    <button
                      type="button"
                      onClick={() => setShowPassword((v) => !v)}
                      aria-label={showPassword ? "Hide password" : "Show password"}
                      className="absolute right-3 top-1/2 -translate-y-1/2 rounded p-1 text-slate-400 transition hover:text-white"
                    >
                      {showPassword ? (
                        <EyeOff className="h-4 w-4" />
                      ) : (
                        <Eye className="h-4 w-4" />
                      )}
                    </button>
                  </div>
                </div>

                <motion.button
                  type="submit"
                  disabled={loading}
                  whileHover={{ scale: 1.015 }}
                  whileTap={{ scale: 0.985 }}
                  className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-400 to-cyan-400 px-5 py-3 text-sm font-semibold text-slate-950 shadow-lg shadow-emerald-500/20 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {loading ? "Signing in..." : "Sign In to Console"}
                  {!loading && <ArrowRight className="h-4 w-4" />}
                </motion.button>
              </form>

              <div className="mt-6 flex items-center justify-between border-t border-white/10 pt-5 text-xs text-slate-500">
                <span className="inline-flex items-center gap-1.5">
                  <KeyRound className="h-3.5 w-3.5 text-amber-300" />
                  Have an mg_live_ key?
                </span>
                <Link
                  href="/usage"
                  className="font-medium text-emerald-400 transition hover:text-emerald-300"
                >
                  Check usage instead →
                </Link>
              </div>
            </div>
          </div>
        </motion.div>
      </main>
    </div>
  );
}
