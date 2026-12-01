import { Button } from '@/components/ui/button';
import { ArrowLeft, FileQuestion, Home } from 'lucide-react';
import { useEffect } from 'react';
import { Link, useLocation, useNavigate } from 'react-router';

const NOT_FOUND_TITLE = '404 - Halaman Tidak Ditemukan | Nusantara Kita';

export const NotFound = () => {
  const location = useLocation();
  const navigate = useNavigate();

  useEffect(() => {
    const previousTitle = document.title;
    document.title = NOT_FOUND_TITLE;
    return () => {
      document.title = previousTitle;
    };
  }, []);

  const handleGoBack = () => {
    if (window.history.state?.idx > 0) {
      navigate(-1);
      return;
    }
    navigate('/');
  };

  return (
    <main
      aria-labelledby="not-found-title"
      className="bg-background text-foreground flex min-h-dvh w-full items-center justify-center px-4 py-8"
    >
      <div className="border-border/80 bg-card/40 relative flex w-full max-w-xl flex-col items-center overflow-hidden rounded-xl border px-6 py-14 text-center shadow-2xs sm:px-10 sm:py-16">
        <div
          aria-hidden="true"
          className="bg-grid-pattern text-foreground pointer-events-none absolute inset-0 opacity-[0.03] dark:opacity-[0.06]"
        />

        <div className="relative z-10 flex flex-col items-center space-y-4">
          <div className="border-primary/20 bg-primary/10 text-primary inline-flex items-center gap-2 rounded-md border px-2.5 py-1 font-mono text-xs font-semibold">
            <FileQuestion
              aria-hidden="true"
              className="h-3.5 w-3.5"
            />
            <span>404 • Not Found</span>
          </div>

          <p
            aria-hidden="true"
            className="text-foreground font-mono text-5xl font-bold tracking-tighter sm:text-6xl"
          >
            404
          </p>

          <h1
            id="not-found-title"
            className="text-foreground text-2xl font-bold tracking-tight sm:text-3xl"
          >
            Halaman Tidak Ditemukan
          </h1>

          <p className="text-muted-foreground max-w-md text-sm leading-relaxed sm:text-base">
            Maaf, halaman{' '}
            <code className="bg-muted text-foreground rounded-md px-1.5 py-0.5 font-mono text-xs break-all">
              {location.pathname}
            </code>{' '}
            yang Anda tuju tidak tersedia atau telah dipindahkan.
          </p>

          <div className="flex flex-wrap items-center justify-center gap-3 pt-3">
            <Button
              type="button"
              onClick={handleGoBack}
              className="cursor-pointer"
            >
              <ArrowLeft
                aria-hidden="true"
                className="h-4 w-4"
              />
              <span>Kembali</span>
            </Button>

            <Button
              asChild
              variant="outline"
            >
              <Link to="/">
                <Home
                  aria-hidden="true"
                  className="h-4 w-4"
                />
                <span>Halaman Utama</span>
              </Link>
            </Button>
          </div>
        </div>
      </div>
    </main>
  );
};
