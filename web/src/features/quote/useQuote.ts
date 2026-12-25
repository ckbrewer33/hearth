import { useToday } from '../../lib/dates';
import { send, useApi } from '../../lib/useApi';

/** Matches Quote in internal/quote/quote.go. */
export type Quote = {
  id: number;
  text: string;
  /** Who said it or where it's from; '' if not given. */
  source: string;
};

export type QuoteInput = Pick<Quote, 'text' | 'source'>;

/** Today's quote for the wall, re-read every 5 minutes: undefined while loading, null when there are none. */
export function useQuote() {
  // The server goes by its own date. This one only changes the path at midnight, which makes useApi load again.
  const { data, error } = useApi<{ quote: Quote | null }>(`/api/quote/today?date=${useToday()}`, 5 * 60_000);
  return { quote: data?.quote, error };
}

/** Every quote, for Settings. */
export function useQuoteList() {
  const { data, error, run } = useApi<Quote[]>('/api/quote');
  return {
    quotes: data,
    error,
    add: (quote: QuoteInput) => run('/api/quote', send('POST', quote)),
    update: (id: number, quote: QuoteInput) => run(`/api/quote/${id}`, send('PUT', quote)),
    remove: (id: number) => run(`/api/quote/${id}`, send('DELETE')),
  };
}
