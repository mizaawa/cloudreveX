import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
export function useText() {
  const { t } = useTranslation("application");
  return (key: string, values?: { count: number }) => t("market." + key, values);
}
export interface Product {
  id: number;
  kind: "capacity" | "member" | "points";
  value: number;
  days: number;
  price: number;
  active: boolean;
  name: string;
}
export interface Order {
  id: number;
  label: string;
  kind: string;
  price: number;
  state: string;
  buyer: number;
  ends_at?: string;
  created_at: string;
}
export interface Wallet {
  products: Product[];
  orders: Order[];
  ledger: { id: number; reason: string; delta: number; order_id: number }[];
  points: number;
  capacity: number;
  group: string;
  membership_until?: string;
}
export interface MarketRules {
  anonymous_writes: boolean;
  commission: number;
}
export interface MarketAdmin {
  products: Product[];
  pending: Order[];
  groups: { id: number; name: string }[];
  rules: MarketRules;
}
export interface AccessRules {
  members: number;
  guests: number;
  users?: Record<number, number>;
  groups?: Record<number, number>;
}
export const defaultAccess: AccessRules = { members: 17, guests: 17 };
export function useResource<T>(url: string) {
  const dispatch = useAppDispatch();
  const [data, set] = useState<T>(),
    [error, fail] = useState(false),
    [tick, refresh] = useState(0);
  useEffect(() => {
    let live = true;
    fail(false);
    dispatch(send<T>(url))
      .then((v) => {
        if (live) set(v);
      })
      .catch(() => {
        if (live) fail(true);
      });
    return () => {
      live = false;
    };
  }, [url, dispatch, tick]);
  return { data, error, reload: useCallback(() => refresh((n) => n + 1), []) };
}
export const money = (value: number) =>
  new Intl.NumberFormat(undefined, { style: "currency", currency: "CNY" }).format(value / 100);
