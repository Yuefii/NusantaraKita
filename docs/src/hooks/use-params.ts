import { useCallback, useMemo } from 'react';
import { useSearchParams } from 'react-router';

const parsePositiveInt = (value: string | null, fallback: number): number => {
  if (value === null) return fallback;
  const parsed = Number.parseInt(value, 10);
  if (Number.isNaN(parsed) || parsed < 1) return fallback;
  return parsed;
};

const useParams = () => {
  const [searchParams, setSearchParams] = useSearchParams();

  const params = useMemo(() => {
    const pagination = searchParams.get('pagination');
    const limit = searchParams.get('limit');
    const halaman = searchParams.get('halaman');

    return {
      pagination: pagination !== null ? pagination === 'true' : true,
      limit: parsePositiveInt(limit, 10),
      halaman: parsePositiveInt(halaman, 1),
    };
  }, [searchParams]);

  const setParams = useCallback(
    (newParams: Partial<ParamsApi>) => {
      const updatedParams = new URLSearchParams(searchParams);

      if (newParams.limit !== undefined) {
        updatedParams.set('limit', String(newParams.limit));
        updatedParams.set('halaman', '1');
      } else if (newParams.halaman !== undefined) {
        updatedParams.set('halaman', String(newParams.halaman));
      }

      setSearchParams(updatedParams);
    },
    [searchParams, setSearchParams],
  );

  return {
    params,
    setParams,
  };
};

export default useParams;
