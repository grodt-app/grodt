import {
  MutationCache,
  QueryCache,
  QueryClient,
  QueryClientProvider,
} from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { ApiError, endsSession } from "./api";
import { meQuery } from "./queries";
import "@grodt/piggybank";

const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({
    // A session that ended while the app was open: asking again who is logged in shows login.
    onError: (err, query) => {
      if (endsSession(err, query.queryKey[0] !== "me"))
        queryClient.invalidateQueries({ queryKey: meQuery.queryKey });
    },
  }),
  mutationCache: new MutationCache({
    // A write whose session ended, such as a form saved after it did, shows login as a read would. The guard keeps
    // login's own wrong password, a 401 too, from putting the app back to pending.
    onError: (err) => {
      if (
        endsSession(
          err,
          queryClient.getQueryData(meQuery.queryKey) !== undefined,
        )
      )
        queryClient.invalidateQueries({ queryKey: meQuery.queryKey });
    },
  }),
  defaultOptions: {
    queries: {
      // A 4xx answer will not change by asking again.
      retry: (failures, err) =>
        !(err instanceof ApiError && err.status >= 400 && err.status < 500) &&
        failures < 3,
    },
  },
});

const root = document.getElementById("root");
if (!root) throw new Error("No #root element in index.html");
createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <App />
    </QueryClientProvider>
  </StrictMode>,
);
