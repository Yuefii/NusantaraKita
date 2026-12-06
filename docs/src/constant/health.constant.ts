import type { ResponseJsonListItem } from '@/components/ui/response-json-structure';

export const statusTableHeaders = ['Code', 'Description', 'Example'];

export const healthResponseStructureData: ResponseJsonListItem[] = [
  {
    name: 'status',
    details: '(string) - Status kesehatan server (ok atau error)',
  },
  {
    name: 'database',
    details: '(string) - Status koneksi database (connected atau disconnected)',
  },
];

export const responseExampleHealthOk = {
  status: 'ok',
  database: 'connected',
};

export const responseExampleHealthError = {
  status: 'error',
  database: 'disconnected',
};

export const statusTableRows = [
  {
    Code: '200',
    Description: 'Server berjalan normal dan koneksi database terhubung',
    Example: JSON.stringify(responseExampleHealthOk, null, 2),
  },
  {
    Code: '503',
    Description: 'Service Unavailable - Koneksi database terputus',
    Example: JSON.stringify(responseExampleHealthError, null, 2),
  },
];
