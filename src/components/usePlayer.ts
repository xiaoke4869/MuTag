import { useEffect, useMemo, useState } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PlayerService, events } from "../lib/services";
import { playable, usePlay, useTrackCover, useTracks } from "../lib/library";
import { playbackErrorMessage } from "../lib/error-message";

export function usePlayer(mini = false) {
  const client = useQueryClient();
  const query = useQuery({
    queryKey: ["player"], queryFn: PlayerService.state,
    refetchInterval: q => q.state.data?.status === "playing" ? 500 : 3000, retry: false,
  });
  useEffect(() => events.player.on(next => { client.setQueryData(["player"], next); }), [client]);
  const { data: tracks = [] } = useTracks(!mini || (!!query.data && !query.data.trackId));
  const [error, setError] = useState("");
  const play = usePlay();
  const state = query.data;
  const playing = state?.status === "playing";
  const current = tracks.find(t => t.id === state?.trackId);
  const { data: ids } = useQuery<string[]>({ queryKey: ["queue"], queryFn: skipToken });
  const defaultQueue = useMemo(() => tracks.filter(playable).map(t => t.id), [tracks]);
  const queue = state?.queueLength && ids ? ids : defaultQueue;
  const track = current ?? (state?.trackId ? state : tracks.find(t => t.id === queue[0]));
  const trackId = state?.trackId || queue[0] || "";
  const coverUrl = useTrackCover(trackId, track?.coverUrl);
  const refresh = () => client.invalidateQueries({ queryKey: ["player"] });
  const control = useMutation({
    mutationFn: async (action: "toggle" | "next" | "prev") => {
      if (!state?.trackId) {
        const id = queue[action === "prev" ? queue.length - 1 : action === "next" ? 1 % queue.length : 0];
        if (id) await play.mutateAsync({ rows: tracks, id });
      } else await PlayerService[action]();
    },
    onSuccess: () => { setError(""); void refresh(); }, onError: e => setError(playbackErrorMessage(e)),
  });
  const position = state?.position ?? 0;
  const duration = state?.duration || track?.duration || 0;
  const vol = state?.volume ?? 0.8;
  const disabled = !!query.error || !track || control.isPending;
  return { query, state, tracks, track, trackId, queue, coverUrl, position, playing, duration, vol,
    control, disabled, refresh, error, setError };
}
