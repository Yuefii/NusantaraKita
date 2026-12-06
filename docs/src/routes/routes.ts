import AppLayout from '@/components/layouts/app-layout';
import { createBrowserRouter, redirect } from 'react-router';

export const routers = createBrowserRouter([
  {
    path: '/',
    Component: AppLayout,
    // loader: loadRootData,
    children: [
      {
        path: '/',
        lazy: async () => ({
          Component: (await import('@/pages/overview')).default,
        }),
      },
      {
        path: '/tentang-api',
        lazy: async () => ({
          Component: (await import('@/pages/about-api')).default,
        }),
      },
      {
        path: '/panduan-instalasi',
        lazy: async () => ({
          Component: (await import('@/pages/installation-guide'))
            .InstallationGuide,
        }),
      },
      {
        path: '/paduan-instalasi',
        loader: () => redirect('/panduan-instalasi'),
      },
      {
        path: '/api-documentation',
        children: [
          {
            path: 'get-provinsi',
            lazy: async () => ({
              Component: (await import('@/pages/get-provinsi')).GetProvinsi,
            }),
          },
          {
            path: 'get-kabupaten-kota',
            lazy: async () => ({
              Component: (await import('@/pages/get-kabupaten-kota'))
                .GetKabupatenKota,
            }),
          },
          {
            path: 'get-kecamatan',
            lazy: async () => ({
              Component: (await import('@/pages/get-kecamatan')).GetKecamatan,
            }),
          },
          {
            path: 'get-desa-kelurahan',
            lazy: async () => ({
              Component: (await import('@/pages/get-desa-kelurahan'))
                .GetDesaKelurahan,
            }),
          },
          {
            path: 'search',
            lazy: async () => ({
              Component: (await import('@/pages/search')).SearchApiDoc,
            }),
          },
          {
            path: 'reverse-geocoding',
            lazy: async () => ({
              Component: (await import('@/pages/reverse-geocoding'))
                .ReverseGeocodingApiDoc,
            }),
          },
          {
            path: 'health',
            lazy: async () => ({
              Component: (await import('@/pages/health')).HealthApiDoc,
            }),
          },
        ],
      },
      {
        path: '/data-wilayah',
        children: [
          {
            path: 'provinsi',
            lazy: async () => ({
              Component: (await import('@/pages/provinsi')).Provinsi,
            }),
          },
          {
            path: 'kabupaten-kota',
            lazy: async () => ({
              Component: (await import('@/pages/kabupaten-kota')).KabupatenKota,
            }),
          },
          {
            path: 'kecamatan',
            lazy: async () => ({
              Component: (await import('@/pages/kecamatan')).Kecamatan,
            }),
          },
          {
            path: 'desa-kelurahan',
            lazy: async () => ({
              Component: (await import('@/pages/desa-kelurahan')).DesaKelurahan,
            }),
          },
        ],
      },
    ],
  },
  {
    path: '*',
    lazy: async () => ({
      Component: (await import('@/pages/not-found')).NotFound,
    }),
  },
]);
