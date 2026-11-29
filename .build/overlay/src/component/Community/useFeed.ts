import { useCallback, useEffect, useRef, useState } from "react";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";

// Reject stale pages when the filter or subject changes or the component unmounts.
export function useFeed<T extends { id: number }>(url: string) {
  const dispatch = useAppDispatch(),
    serial = useRef(0);
  const [rows, setRows] = useState<T[]>([]),
    [busy, setBusy] = useState(false),
    [more, setMore] = useState(false),
    [failed, setFailed] = useState(false);
  const load = useCallback(
    async (before?: number) => {
      const gen = ++serial.current;
      setBusy(true);
      setFailed(false);
      if (!before) {
        setRows([]);
        setMore(false);
      }
      try {
        const data = await dispatch(send<T[]>(url, { params: { before } }));
        if (gen === serial.current) {
          setRows((prev) => (before ? [...prev, ...data] : data));
          setMore(data.length === 50);
        }
      } catch {
        if (gen === serial.current) setFailed(true);
      } finally {
        if (gen === serial.current) setBusy(false);
      }
    },
    [dispatch, url],
  );
  useEffect(() => {
    void load();
    return () => {
      serial.current++;
    };
  }, [load]);
  return { rows, busy, more, failed, refresh: () => load(), next: () => load(rows[rows.length - 1]?.id) };
}
