import { createContext, useContext, type Dispatch } from 'react';

// Type value yang dipakai context
export type ResponseTypeValue = 'TABLE' | 'JSON';

// State type
export interface ResponseTypeState {
  dataType: ResponseTypeValue;
}

// Action type
export type ResponseTypeAction = {
  type: 'SET_RESPONSE_TYPE';
  payload: ResponseTypeValue;
};

// Context types
export interface ResponseTypeContextProps {
  state: ResponseTypeState;
  dispatch: Dispatch<ResponseTypeAction>;
}

// Create context
export const ResponseTypeContext = createContext<
  ResponseTypeContextProps | undefined
>(undefined);

// Custom hook buat akses context
export function useResponseType() {
  const context = useContext(ResponseTypeContext);
  if (!context) {
    throw new Error(
      'useResponseType must be used within a ResponseTypeProvider',
    );
  }
  return context;
}
