"use client";

export default function ApplicationError() {
  return (
    <main className="centered-screen">
      <section className="panel empty">
        <h1>This page couldn’t load</h1>
        <p className="muted">The service may be temporarily unavailable.</p>
        <button type="button" onClick={() => window.location.reload()}>Try again</button>
      </section>
    </main>
  );
}
