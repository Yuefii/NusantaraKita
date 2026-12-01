import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import path from 'path';
import { defineConfig } from 'vite';
import Sitemap from 'vite-plugin-sitemap';
// https://vite.dev/config/

const endpoint = [
  'tentang-api',
  'panduan-instalasi',
  'api-documentation/get-provinsi',
  'api-documentation/get-kabupaten-kota',
  'api-documentation/get-kecamatan',
  'api-documentation/get-desa-kelurahan',
  'api-documentation/search',
  'api-documentation/reverse-geocoding',
  'data-wilayah/provinsi',
  'data-wilayah/kabupaten-kota',
  'data-wilayah/kecamatan',
  'data-wilayah/desa-kelurahan',
];
const dynamicRoutes = endpoint.map((item) => `/${item}`);
export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    Sitemap({ hostname: 'https://nusantarakita.web.id', dynamicRoutes }),
  ],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return;
          if (id.includes('leaflet') || id.includes('react-leaflet')) {
            return 'vendor-leaflet';
          }
          if (
            id.includes('/react/') ||
            id.includes('/react-dom/') ||
            id.includes('react-router')
          ) {
            return 'vendor-react';
          }
          if (id.includes('@tanstack/react-query') || id.includes('axios')) {
            return 'vendor-query';
          }
          if (id.includes('@radix-ui')) {
            return 'vendor-radix';
          }
        },
      },
    },
  },
});
