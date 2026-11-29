import React, { useEffect, useState } from "react";
import { Button, MenuItem, Stack, TextField, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
interface Option {
  id: number;
  key: string;
  name: string;
}
export default function FolderPolicy({ uri, initial }: { uri: string; initial?: string }) {
  const { t } = useTranslation(),
    dispatch = useAppDispatch(),
    [options, setOptions] = useState<Option[]>([]),
    [value, setValue] = useState(0),
    [busy, setBusy] = useState(true),
    [saved, setSaved] = useState(false);
  useEffect(() => {
    let alive = true;
    setBusy(true);
    setSaved(false);
    setOptions([]);
    dispatch(send<Option[]>("/file/policy-options"))
      .then((o) => {
        if (alive) {
          setOptions(o);
          setValue(o.find((p) => p.key === initial)?.id ?? 0);
        }
      })
      .catch(() => {})
      .finally(() => {
        if (alive) setBusy(false);
      });
    return () => {
      alive = false;
    };
  }, [uri, initial, dispatch]);
  const save = async () => {
    setBusy(true);
    setSaved(false);
    try {
      await dispatch(send("/file/mount", { method: "PUT", data: { uri, policy: value } }));
      setSaved(true);
    } catch {
      /* reported by send */
    } finally {
      setBusy(false);
    }
  };
  return (
    <Stack direction="row" alignItems="center" gap={1} sx={{ my: 1 }}>
      <TextField
        size="small"
        select
        label={t("parity.folderPolicy")}
        sx={{ minWidth: 160 }}
        value={value}
        disabled={busy || !options.length}
        onChange={(e) => {
          setValue(Number(e.target.value));
          setSaved(false);
        }}
      >
        <MenuItem value={0}>{t("parity.inherit")}</MenuItem>
        {options.map((p) => (
          <MenuItem key={p.id} value={p.id}>
            {p.name}
          </MenuItem>
        ))}
      </TextField>
      <Button disabled={busy || !options.length} onClick={save}>
        {t("parity.save")}
      </Button>
      {saved && <Typography role="status">{t("parity.saved")}</Typography>}
    </Stack>
  );
}
