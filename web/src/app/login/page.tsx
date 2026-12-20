"use client";

import { useState, FormEvent } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  ArrowLeft,
  ArrowRight,
  Eye,
  EyeOff,
  Layers,
  Lock,
  Mail,
  ShieldCheck,
} from "lucide-react";

const ADMIN_API_URL =
  process.env.NEXT_PUBLIC_ADMIN_API_URL ?? "http://localhost:8081";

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
      <div
        aria-hidden
        className="pointer-events-none fixed inset-0 bg-grid-pattern opacity-70"
      />
      <div
        aria-hidden
        className="pointer-events-none fixed -top-40 left-0 h-[460px] w-[55vw] rounded-full bg-emerald-500/10 blur-[120px]"
      />
      <div
        aria-hidden
        className="pointer-events-none fixed bottom-0 right-0 h-[420px] w-[45vw] rounded-full bg-cyan-500/10 blur-[120px]"
      />

      {/* Top Bar */}
      <header className="relative z-10 w-full border-b border-white/10 bg-[#05070b]/85 backdrop-blur-xl">
        <div className="flex h-16 w-full items-center justify-between px-5 sm:px-8 lg:px-12 xl:px-16">
          <Link href="/" className="flex items-center gap-3">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400/20 to-cyan-400/20 ring-1 ring-emerald-400/40">
              <Layers className="h-4 w-4 text-emerald-300" />
            </span>
            <span className="text-base font-bold tracking-tight text-white">
              ModelGate
            </span>
          </Link>

          <div className="flex items-center gap-4 text-xs sm:text-sm">
            <Link
              href="/usage"
              className="text-slate-400 transition hover:text-white"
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
      </header>

      {/* Main Split Content */}
      <main className="relative z-10 grid w-full flex-1 items-center gap-10 px-5 py-12 sm:px-8 lg:grid-cols-12 lg:px-12 xl:px-16">
        {/* Left Info Panel */}
        <div className="hidden lg:col-span-6 lg:block">
          <div className="inline-flex items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 text-xs font-medium text-emerald-300">
            <ShieldCheck className="h-3.5 w-3.5" />
            Admin Control Plane
          </div>
          <h1 className="mt-5 text-4xl font-extrabold tracking-tight text-white xl:text-5xl">
            Manage keys, routing, and{" "}
            <span className="bg-gradient-to-r from-emerald-400 to-cyan-300 bg-clip-text text-transparent">
              live ClickHouse logs.
            </span>
          </h1>
          <p className="mt-4 max-w-xl text-base leading-relaxed text-slate-400">
            Sign in with your ModelGate admin credentials to issue scoped{" "}
            <code className="text-emerald-300">mg_live_</code> keys, monitor
            provider health, and watch real-time gateway telemetry.
          </p>

          <div className="mt-8 grid max-w-xl grid-cols-2 gap-4">
            <div className="rounded-xl border border-white/10 bg-[#0b0f17] p-4">
              <div className="font-mono text-xs text-emerald-400">
                POST /admin/auth/login
              </div>
              <div className="mt-1 text-xs text-slate-400">
                HS256 JWT session valid for 24 hours
              </div>
            </div>
            <div className="rounded-xl border border-white/10 bg-[#0b0f17] p-4">
              <div className="font-mono text-xs text-cyan-400">
                GET /admin/stream/metrics
              </div>
              <div className="mt-1 text-xs text-slate-400">
                Live SSE telemetry from ClickHouse
              </div>
            </div>
          </div>
        </div>

        {/* Right Login Card */}
        <div className="mx-auto w-full max-w-md lg:col-span-6 lg:max-w-lg">
          <div className="overflow-hidden rounded-2xl border border-white/15 bg-[#0b0f17] p-7 shadow-2xl shadow-black/60 sm:p-9">
            <div className="mb-6">
              <h2 className="text-2xl font-bold tracking-tight text-white">
                Admin Sign In
              </h2>
              <p className="mt-1.5 text-sm text-slate-400">
                Authenticate against the ModelGate Admin API.
              </p>
            </div>

            {error && (
              <div className="mb-5 rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs leading-relaxed text-rose-200">
                {error}
              </div>
            )}

            <form onSubmit={handleSubmit} className="space-y-5">
              <div>
                <label
                  htmlFor="email"
                  className="mb-2 block text-xs font-medium uppercase tracking-wider text-slate-400"
                >
                  Admin Email
                </label>
                <div className="relative">
                  <Mail className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-500" />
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
                <div className="relative">
                  <Lock className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-500" />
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

              <button
                type="submit"
                disabled={loading}
                className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-400 to-cyan-400 px-5 py-3 text-sm font-semibold text-slate-950 shadow-lg shadow-emerald-500/20 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-60"
              >
                {loading ? "Signing in..." : "Sign In to Console"}
                {!loading && <ArrowRight className="h-4 w-4" />}
              </button>
            </form>

            <div className="mt-6 flex items-center justify-between border-t border-white/10 pt-5 text-xs text-slate-500">
              <span>Not an admin?</span>
              <Link
                href="/usage"
                className="font-medium text-emerald-400 transition hover:text-emerald-300"
              >
                Check key usage instead →
              </Link>
            </div>
          </div>
        </div>
      </main>
    </div>
  );
}
