import Link from "next/link";

export default function NotFound() {
  return (
    <main className="centered-screen">
      <section className="panel empty">
        <h1>Page not found</h1>
        <Link href="/">Return to your dashboard</Link>
      </section>
    </main>
  );
}
