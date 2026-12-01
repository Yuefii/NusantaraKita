'use client';

import React, { useReducer, type ReactNode } from 'react';

import {
  ResponseTypeContext,
  useResponseType,
  type ResponseTypeAction,
  type ResponseTypeState,
} from '@/context/response-type-context';
import { cn } from '@/lib/utils';
import { CiViewTable } from 'react-icons/ci';
import { VscJson } from 'react-icons/vsc';

// Initial state
const initialState: ResponseTypeState = {
  dataType: 'TABLE',
};

// Reducer function
function responseTypeReducer(
  state: ResponseTypeState,
  action: ResponseTypeAction,
): ResponseTypeState {
  switch (action.type) {
    case 'SET_RESPONSE_TYPE':
      return { ...state, dataType: action.payload };
    default:
      return state;
  }
}

// Provider component
export const ResponseTypeProvider: React.FC<{ children: ReactNode }> = ({
  children,
}) => {
  const [state, dispatch] = useReducer(responseTypeReducer, initialState);

  return (
    <ResponseTypeContext.Provider value={{ state, dispatch }}>
      {children}
    </ResponseTypeContext.Provider>
  );
};

export default function ResponseTypeSwitch() {
  const { state, dispatch } = useResponseType();

  const handleTableClick = () =>
    dispatch({ type: 'SET_RESPONSE_TYPE', payload: 'TABLE' });
  const handleJsonClick = () =>
    dispatch({ type: 'SET_RESPONSE_TYPE', payload: 'JSON' });

  return (
    <div className="border-border bg-muted/60 relative flex w-fit items-center overflow-hidden rounded-lg border p-1">
      {/* Background slider */}
      <div
        className={cn(
          'bg-background absolute left-1 h-8 w-8 rounded-md shadow-xs transition-transform duration-200 ease-in-out',
          state.dataType === 'TABLE' ? 'translate-x-0' : 'translate-x-full',
        )}
      />

      {/* Table Button */}
      <button
        onClick={handleTableClick}
        className={cn(
          'relative z-10 flex h-8 w-8 cursor-pointer items-center justify-center text-lg transition-colors duration-150',
          state.dataType === 'TABLE'
            ? 'text-foreground font-semibold'
            : 'text-muted-foreground hover:text-foreground',
        )}
        aria-label="Table View"
        title="Tampilan Tabel"
      >
        <CiViewTable className="h-5 w-5" />
      </button>

      {/* JSON Button */}
      <button
        onClick={handleJsonClick}
        className={cn(
          'relative z-10 flex h-8 w-8 cursor-pointer items-center justify-center text-lg transition-colors duration-150',
          state.dataType === 'JSON'
            ? 'text-foreground font-semibold'
            : 'text-muted-foreground hover:text-foreground',
        )}
        aria-label="JSON View"
        title="Tampilan JSON"
      >
        <VscJson className="h-5 w-5" />
      </button>
    </div>
  );
}
