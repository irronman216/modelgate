import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "ModelGate — LLM Gateway & Observability Platform",
  description:
    "One OpenAI-compatible API in front of every AI model. Route, cache, rate-limit, fail over, and watch every token and dollar in real time.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className="dark">
      <body className="min-h-screen bg-[#07090e] text-[#e6edf7] selection:bg-emerald-500/30 selection:text-emerald-200">
        {children}
      </body>
    </html>
  );
}
