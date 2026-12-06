import Code from '@/components/ui/code';
import EndpointUrl from '@/components/ui/endpoint-url';
import { Notes, type NotesProps } from '@/components/ui/notes';
import ResponseSuccess from '@/components/ui/response-success';
import Table from '@/components/ui/table';
import {
  healthResponseStructureData,
  responseExampleHealthError,
  responseExampleHealthOk,
  statusTableHeaders,
  statusTableRows,
} from '@/constant/health.constant';
import { Activity } from 'lucide-react';

const notesItems: NotesProps['items'] = [
  'Endpoint /health tidak menggunakan prefix versi /v2.',
  'Cocok digunakan untuk readiness probe, liveness probe (Kubernetes/Docker), atau monitoring uptime.',
  'Status 503 Service Unavailable dikembalikan ketika ping ke database gagal.',
];

export const HealthApiDoc = () => {
  return (
    <article className="text-foreground w-full space-y-10 transition-all">
      {/* Header */}
      <div className="space-y-3">
        <div className="inline-flex items-center gap-2 rounded-md border border-emerald-500/20 bg-emerald-500/10 px-2.5 py-1 text-xs font-semibold text-emerald-600 dark:text-emerald-400">
          <Activity className="h-3.5 w-3.5" />
          <span>API Reference • GET /health</span>
        </div>
        <h1 className="text-foreground text-3xl font-bold tracking-tight sm:text-4xl">
          Health Check
        </h1>
        <p className="text-muted-foreground text-base leading-relaxed sm:text-lg">
          Memeriksa status ketersediaan server API dan koneksi database secara
          real-time untuk kebutuhan monitoring maupun container health check.
        </p>
      </div>

      <hr className="border-border/60" />

      {/* 1. Endpoints Section */}
      <section
        id="endpoint"
        className="scroll-mt-20 space-y-4"
      >
        <h2 className="group border-border/50 text-foreground flex items-center gap-2 border-b pb-2 text-xl font-bold tracking-tight sm:text-2xl">
          <span>Endpoint URL</span>
          <a
            href="#endpoint"
            className="text-muted-foreground/40 opacity-0 transition-opacity group-hover:opacity-100"
          >
            #
          </a>
        </h2>
        <EndpointUrl
          method="GET"
          url="https://api.nusantarakita.web.id/health"
        />
      </section>

      {/* 2. Response Structure Section */}
      <section
        id="struktur-response"
        className="scroll-mt-20 space-y-4"
      >
        <h2 className="group border-border/50 text-foreground flex items-center gap-2 border-b pb-2 text-xl font-bold tracking-tight sm:text-2xl">
          <span>Struktur Data Response</span>
          <a
            href="#struktur-response"
            className="text-muted-foreground/40 opacity-0 transition-opacity group-hover:opacity-100"
          >
            #
          </a>
        </h2>
        <ResponseSuccess items={healthResponseStructureData} />
      </section>

      {/* 3. Response Examples Section */}
      <section
        id="contoh-response"
        className="scroll-mt-20 space-y-6"
      >
        <h2 className="group border-border/50 text-foreground flex items-center gap-2 border-b pb-2 text-xl font-bold tracking-tight sm:text-2xl">
          <span>Contoh Response JSON</span>
          <a
            href="#contoh-response"
            className="text-muted-foreground/40 opacity-0 transition-opacity group-hover:opacity-100"
          >
            #
          </a>
        </h2>

        <div className="space-y-6">
          <div className="space-y-2">
            <h3 className="text-foreground text-sm font-semibold">
              Contoh Response Sehat (200 OK):
            </h3>
            <Code
              content={JSON.stringify(responseExampleHealthOk, null, 2)}
              showCopyButton
            />
          </div>

          <div className="space-y-2">
            <h3 className="text-foreground text-sm font-semibold">
              Contoh Response Gangguan Database (503 Service Unavailable):
            </h3>
            <Code
              content={JSON.stringify(responseExampleHealthError, null, 2)}
              showCopyButton
            />
          </div>
        </div>
      </section>

      {/* 4. Status Code & Error Handling Section */}
      <section
        id="error-handling"
        className="scroll-mt-20 space-y-4"
      >
        <h2 className="group border-border/50 text-foreground flex items-center gap-2 border-b pb-2 text-xl font-bold tracking-tight sm:text-2xl">
          <span>Status Response</span>
          <a
            href="#error-handling"
            className="text-muted-foreground/40 opacity-0 transition-opacity group-hover:opacity-100"
          >
            #
          </a>
        </h2>
        <Table
          columnHeaders={statusTableHeaders}
          rowData={statusTableRows}
        />
      </section>

      {/* Notes / Callout */}
      <Notes items={notesItems} />
    </article>
  );
};
