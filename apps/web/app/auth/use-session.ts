"use client";

import { useEffect, useSyncExternalStore } from "react";
import { getServerState, getState, initSession, subscribe } from "./session";

/** Subscribes to the in-memory session and starts the adapter once. */
export function useSession() {
  const state = useSyncExternalStore(subscribe, getState, getServerState);
  useEffect(() => {
    void initSession();
  }, []);
  return state;
}
