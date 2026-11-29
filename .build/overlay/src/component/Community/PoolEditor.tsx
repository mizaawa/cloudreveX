import React, { useEffect, useState } from "react";
import { Button, Stack, TextField } from "@mui/material";
import { useTranslation } from "react-i18next";
import { getStoragePolicyList } from "../../api/api";
import { StoragePolicy } from "../../api/dashboard";
import { PolicyType } from "../../api/explorer";
import { useAppDispatch } from "../../redux/hooks";
import type { AddWizardProps } from "../Admin/StoragePolicy/AddWizardDialog";

type Member = { id: number; weight: number };
export function PoolEditor({ policy, onChange }: { policy: StoragePolicy; onChange: (p: StoragePolicy) => void }) {
  const dispatch = useAppDispatch(),
    { t } = useTranslation("dashboard"),
    [leaves, setLeaves] = useState<StoragePolicy[]>([]);
  const members: Member[] = policy.settings?.members ?? [];
  useEffect(() => {
    let alive = true;
    dispatch(getStoragePolicyList({ page: 1, page_size: 1000, order_by: "id", order_direction: "asc" }))
      .then((r) => {
        if (alive) setLeaves(r.policies.filter((p) => p.type !== PolicyType.load_balance));
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [dispatch]);
  const weight = (id: number, w: number) =>
    onChange({
      ...policy,
      settings: {
        ...policy.settings,
        members: [...members.filter((m) => m.id !== id), ...(w > 0 ? [{ id, weight: w }] : [])],
      },
    });
  return (
    <Stack gap={2} sx={{ p: 2 }}>
      <TextField
        required
        label={t("policy.name")}
        value={policy.name}
        onChange={(e) => onChange({ ...policy, name: e.target.value })}
      />
      {leaves.map((p) => (
        <TextField
          key={p.id}
          type="number"
          label={t("policy.poolWeight", { name: p.name })}
          helperText={t("policy.poolWeightHelp")}
          inputProps={{ min: 0, max: 10000, step: 1 }}
          value={members.find((m) => m.id === p.id)?.weight ?? 0}
          onChange={(e) => {
            const w = Number(e.target.value);
            if (Number.isSafeInteger(w) && w >= 0 && w <= 10000) weight(p.id, w);
          }}
        />
      ))}
    </Stack>
  );
}
export function PoolWizard({ onSubmit }: AddWizardProps) {
  const { t } = useTranslation("dashboard"),
    [p, setP] = useState<StoragePolicy>({ id: 0, type: PolicyType.load_balance, name: "", edges: {} });
  return (
    <>
      <PoolEditor policy={p} onChange={setP} />
      <Button disabled={!p.name.trim() || !p.settings?.members?.length} onClick={() => onSubmit(p)}>
        {t("policy.createPool")}
      </Button>
    </>
  );
}
