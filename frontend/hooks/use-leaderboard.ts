"use client";

import * as React from "react";
import { LeaderboardService } from "@/lib/services/leaderboard";
import type {
  LeaderboardListResponse,
  LeaderboardEntry,
  UserRankResponse,
} from "@/lib/services/leaderboard";

export const useLeaderboard = () => {
  const [data, setData] = React.useState<LeaderboardListResponse | null>(null);
  const [allItems, setAllItems] = React.useState<LeaderboardEntry[]>([]);
  const [myRank, setMyRank] = React.useState<UserRankResponse | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [loadingMore, setLoadingMore] = React.useState(false);
  const [myRankLoading, setMyRankLoading] = React.useState(true);
  const [error, setError] = React.useState<Error | null>(null);

  const [revision, refresh] = React.useReducer((n: number) => n + 1, 0);
  const generation = React.useRef<symbol | null>(null);

  React.useEffect(() => {
    const id = Symbol();
    generation.current = id;
    LeaderboardService.getList({ page: 1, page_size: 50 })
      .then(response => {
        if (id !== generation.current) return;
        setData(response);
        setAllItems(response.items);
      })
      .catch(err => {
        if (id === generation.current) setError(err);
      })
      .finally(() => {
        if (id === generation.current) setLoading(false);
      });
    LeaderboardService.getMyRank()
      .catch(() => null)
      .then(response => {
        if (id !== generation.current) return;
        setMyRank(response);
        setMyRankLoading(false);
      });
    return () => { generation.current = null; };
  }, [revision]);

  const hasMore = !!data && data.page * data.page_size < data.total;
  const loadNextPage = React.useCallback(async () => {
    if (!data || !hasMore || loading || loadingMore || error) return;
    const id = generation.current;
    setLoadingMore(true);
    setError(null);
    try {
      const response = await LeaderboardService.getList({ page: data.page + 1, page_size: data.page_size });
      if (id !== generation.current) return;
      setData(response);
      setAllItems(prev => [...prev, ...response.items]);
    } catch (err) {
      if (id === generation.current && err instanceof Error) setError(err);
    } finally {
      if (id === generation.current) setLoadingMore(false);
    }
  }, [data, hasMore, loading, loadingMore, error]);

  const handleRefresh = React.useCallback(() => {
    setData(null);
    setAllItems([]);
    setLoading(true);
    setLoadingMore(false);
    setMyRankLoading(true);
    setError(null);
    refresh();
  }, []);

  return {
    data,
    items: allItems,
    myRank,
    loading,
    loadingMore,
    myRankLoading,
    error,
    hasMore,
    loadNextPage,
    refresh: handleRefresh,
  };
};
