import { useState } from "react";
import {
  Accordion,
  AccordionSummary,
  AccordionDetails,
  Alert,
  Button,
  Checkbox,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  FormControlLabel,
  LinearProgress,
  MenuItem,
  Stack,
  Switch,
  TextField,
  Typography,
} from "@mui/material";
import ExpandMore from "@mui/icons-material/ExpandMore";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
import { AccessRules, defaultAccess, useText, useResource } from "./market";
function Bits({ label, value, onChange }: { label: string; value: number; onChange: (v: number) => void }) {
  const t = useText();
  return (
    <Stack role="group" aria-label={label}>
      <Typography variant="subtitle2">{label}</Typography>
      <Stack direction="row" flexWrap="wrap">
        {["read", "modify", "create", "remove", "list"].map((k, i) => (
          <FormControlLabel
            sx={{ mr: 1, ml: 0 }}
            key={k}
            label={t(k)}
            control={
              <Checkbox
                size="small"
                checked={!!(value & (1 << i))}
                onChange={(_, checked) => onChange(checked ? value | (1 << i) : value & ~(1 << i))}
              />
            }
          />
        ))}
      </Stack>
    </Stack>
  );
}
export function AccessEditor({ value, onChange }: { value: AccessRules; onChange: (v: AccessRules) => void }) {
  const t = useText(),
    [kind, K] = useState<"users" | "groups">("users"),
    [id, I] = useState("");
  const explicit = (k: "users" | "groups", n: number, v?: number) => {
    const rules = { ...value[k] };
    if (v === undefined) delete rules[n];
    else rules[n] = v;
    onChange({ ...value, [k]: rules });
  };
  return (
    <Stack spacing={1.5}>
      <Typography color="text.secondary" variant="body2">
        {t("accessHint")}
      </Typography>
      {(["members", "guests"] as const).map((k) => (
        <Bits key={k} label={t(k)} value={value[k]} onChange={(v) => onChange({ ...value, [k]: v })} />
      ))}
      {(["users", "groups"] as const).flatMap((k) =>
        Object.entries(value[k] ?? {}).map(([n, m]) => (
          <Stack key={k + n}>
            <Bits label={t(k) + " #" + n} value={m} onChange={(v) => explicit(k, Number(n), v)} />
            <Button sx={{ alignSelf: "flex-start" }} onClick={() => explicit(k, Number(n))}>
              {t("removeRule")}
            </Button>
          </Stack>
        )),
      )}
      <Stack direction={{ xs: "column", sm: "row" }} gap={1}>
        <TextField
          select
          size="small"
          value={kind}
          label={t("choose")}
          onChange={(e) => K(e.target.value as typeof kind)}
        >
          {["users", "groups"].map((k) => (
            <MenuItem key={k} value={k}>
              {t(k)}
            </MenuItem>
          ))}
        </TextField>
        <TextField size="small" type="number" label={t("subject")} value={id} onChange={(e) => I(e.target.value)} />
        <Button
          disabled={!Number.isSafeInteger(Number(id)) || Number(id) < 1 || value[kind]?.[Number(id)] !== undefined}
          onClick={() => {
            explicit(kind, Number(id), 17);
            I("");
          }}
        >
          {t("add")}
        </Button>
      </Stack>
    </Stack>
  );
}
export function ShareFields({
  price,
  access,
  set,
}: {
  price?: number;
  access?: AccessRules;
  set: (p: number, r: AccessRules) => void;
}) {
  const t = useText();
  return (
    <Accordion disableGutters elevation={0} slotProps={{ transition: { timeout: 0 } }}>
      <AccordionSummary expandIcon={<ExpandMore />}>{t("linkAccess")}</AccordionSummary>
      <AccordionDetails>
        <Stack spacing={2}>
          <TextField
            size="small"
            label={t("price")}
            type="number"
            value={price ?? 0}
            onChange={(e) => set(Math.max(0, Math.trunc(Number(e.target.value))), access ?? defaultAccess)}
            helperText={t("freeHint")}
          />
          <AccessEditor value={access ?? defaultAccess} onChange={(r) => set(price ?? 0, r)} />
        </Stack>
      </AccordionDetails>
    </Accordion>
  );
}
function FileAccessForm({ uri, close }: { uri: string; close: () => void }) {
  const t = useText(),
    dispatch = useAppDispatch(),
    url = "/file/access?" + new URLSearchParams({ uri }),
    { data, error } = useResource<{ access: AccessRules | null }>(url);
  const [draft, S] = useState<AccessRules | null | undefined>(),
    [busy, B] = useState(false);
  const current = draft === undefined ? data?.access : draft;
  return (
    <>
      <DialogTitle>{t("access")}</DialogTitle>
      <DialogContent>
        {error ? (
          <Alert severity="error">{t("fail")}</Alert>
        ) : !data ? (
          <LinearProgress />
        ) : (
          <Stack spacing={2}>
            <FormControlLabel
              label={t("inherit")}
              control={
                <Switch checked={current == null} onChange={(_, inherit) => S(inherit ? null : defaultAccess)} />
              }
            />
            {current && <AccessEditor value={current} onChange={S} />}
          </Stack>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={close}>{t("cancel")}</Button>
        <Button
          variant="contained"
          disabled={busy || !data || draft === undefined}
          onClick={async () => {
            B(true);
            try {
              await dispatch(send(url, { method: "PUT", data: { access: draft, inherit: draft == null } }));
              close();
            } catch {
              /* The request layer shows the error; preserve the draft. */
            } finally {
              B(false);
            }
          }}
        >
          {t("save")}
        </Button>
      </DialogActions>
    </>
  );
}
export function FileAccessButton({ uri }: { uri: string }) {
  const t = useText(),
    [open, S] = useState(false);
  return (
    <>
      <Button size="small" sx={{ alignSelf: "flex-start" }} onClick={() => S(true)}>
        {t("access")}
      </Button>
      <Dialog fullWidth maxWidth="sm" open={open} onClose={() => S(false)}>
        {open && <FileAccessForm uri={uri} close={() => S(false)} />}
      </Dialog>
    </>
  );
}
