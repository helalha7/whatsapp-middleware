import Link from "next/link";
import { requireAccount, sessionJSON } from "@/lib/session";
import type { TenantPage } from "@/lib/types";

export default async function Tenants({ searchParams }: {
  searchParams: Promise<{ page?: string | string[] }>;
}) {
  await requireAccount("platform_admin");
  const { page: requestedPage } = await searchParams;
  const pageNumber = typeof requestedPage === "string" ? Number(requestedPage) : 1;
  const page = Number.isSafeInteger(pageNumber) && pageNumber > 0 ? pageNumber : 1;
  const { tenants, metadata } = await sessionJSON<TenantPage>(`/v1/tenants?page=${page}`);

  return (
    <section className="panel">
      <div className="section-heading">
        <h1>Tenants</h1>
        <p className="muted">
          {metadata.total_records !== undefined
            ? `${metadata.total_records} registered ${metadata.total_records === 1 ? "tenant" : "tenants"}`
            : "Registered WhatsApp businesses"}
        </p>
      </div>
      {tenants.length === 0 ? (
        <p className="list-note muted">No tenants on this page.</p>
      ) : (
        <div className="table-wrap">
          <table>
            <thead><tr><th scope="col">Name</th><th scope="col">WhatsApp business account</th><th scope="col">Phone</th></tr></thead>
            <tbody>
              {tenants.map((tenant) => (
                <tr key={tenant.id}>
                  <th scope="row" dir="auto">{tenant.name}</th>
                  <td>{tenant.waba_id}</td>
                  <td>{tenant.display_phone_number}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {(page > 1 || page < (metadata.last_page ?? 1)) && (
        <nav className="pager" aria-label="Tenant pages">
          {page > 1 && <Link href={`/admin/tenants?page=${page - 1}`}>Previous</Link>}
          <span>Page {page}</span>
          {page < (metadata.last_page ?? 1) && <Link href={`/admin/tenants?page=${page + 1}`}>Next</Link>}
        </nav>
      )}
    </section>
  );
}
