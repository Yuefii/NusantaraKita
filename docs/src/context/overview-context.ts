import { createContext, useContext } from 'react';

// State type
export interface MapState {
  isShowEndpoints: boolean;
  selected: {
    province: ProvinsiApi | null;
    kabKota: KabKotaApi | null;
    kecamatan: KecamatanApi | null;
    desaKel: DesaKelApi | null;
  };
}

// Action type
export type MapAction =
  | { type: 'TOGGLE_ENDPOINTS'; payload: boolean }
  | { type: 'SET_PROVINCE'; payload: ProvinsiApi }
  | { type: 'SET_KABKOTA'; payload: KabKotaApi | null }
  | { type: 'SET_KECAMATAN'; payload: KecamatanApi | null }
  | { type: 'SET_DESA'; payload: DesaKelApi | null }
  | { type: 'RESET_MAP' };

// Context type
export interface OverviewContextType {
  state: MapState;
  dispatch: React.Dispatch<MapAction>;
}

// Create context
export const OverviewContext = createContext<OverviewContextType | undefined>(
  undefined,
);

// Custom hook
export const useOverview = (): OverviewContextType => {
  const context = useContext(OverviewContext);
  if (!context)
    throw new Error('useOverview must be used within an OverviewProvider');

  return context;
};
