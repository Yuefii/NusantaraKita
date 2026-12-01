import {
  OverviewContext,
  type MapAction,
  type MapState,
} from '@/context/overview-context';
import { useReducer, type ReactNode } from 'react';

// Initial state
const initialState: MapState = {
  isShowEndpoints: false,
  selected: {
    province: null,
    kabKota: null,
    kecamatan: null,
    desaKel: null,
  },
};

// Reducer function
function mapReducer(state: MapState, action: MapAction): MapState {
  switch (action.type) {
    case 'TOGGLE_ENDPOINTS':
      return { ...state, isShowEndpoints: action.payload };

    case 'SET_PROVINCE':
      return {
        ...state,
        selected: { ...state.selected, province: action.payload },
      };
    case 'SET_KABKOTA':
      return {
        ...state,
        selected: { ...state.selected, kabKota: action.payload },
      };
    case 'SET_KECAMATAN':
      return {
        ...state,
        selected: { ...state.selected, kecamatan: action.payload },
      };
    case 'SET_DESA':
      return {
        ...state,
        selected: { ...state.selected, desaKel: action.payload },
      };

    case 'RESET_MAP':
      return initialState;

    default:
      return state;
  }
}

// Provider component
export const OverviewProvider = ({ children }: { children: ReactNode }) => {
  const [state, dispatch] = useReducer(mapReducer, initialState);

  return (
    <OverviewContext.Provider value={{ state, dispatch }}>
      {children}
    </OverviewContext.Provider>
  );
};
