import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControlLabel,
  LinearProgress,
  MenuItem,
  Stack,
  Switch,
  TextField,
  Typography,
} from "@mui/material";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
import { MarketAdmin as Model, MarketRules, Order, Product, money, useResource, useText } from "./market";
const initial: Product = { id: 0, name: "", kind: "capacity", price: 10, days: 30, value: 10485760, active: true };
export default function MarketAdmin() {
  const t = useText(),
    dispatch = useAppDispatch(),
    { data, error, reload } = useResource<Model>("/admin/store");
  const [rules, R] = useState<MarketRules>(),
    [p, P] = useState<Product>(),
    [order, O] = useState<Order>(),
    [code, C] = useState(""),
    [busy, B] = useState(false),
    [notice, N] = useState("");
  useEffect(() => {
    if (data) R(data.rules);
  }, [data]);
  const submit = async (path: string, method: string, b: unknown) => {
    B(true);
    try {
      const result = await dispatch(send<{ code?: string }>("/admin/store/" + path, { method, data: b }));
      if (result?.code) C(result.code);
      P(undefined);
      O(undefined);
      N(t("success"));
      reload();
    } catch {
      /* request layer displays the error */
    } finally {
      B(false);
    }
  };
  if (error)
    return (
      <Alert severity="error" action={<Button onClick={reload}>{t("refresh")}</Button>}>
        {t("fail")}
      </Alert>
    );
  if (!data || !rules) return <LinearProgress />;
  const row = { xs: "column", sm: "row" } as const;
  return (
    <Stack spacing={2.5} sx={{ my: 3, maxWidth: 900 }}>
      <Typography variant="h6">{t("rules")}</Typography>
      {notice && (
        <Alert severity="success" onClose={() => N("")}>
          {notice}
        </Alert>
      )}
      <FormControlLabel
        control={<Switch checked={rules.anonymous_writes} onChange={(_, v) => R({ ...rules, anonymous_writes: v })} />}
        label={t("anonymous")}
      />
      <Typography color="text.secondary" variant="body2">
        {t("anonymousHint")}
      </Typography>
      <Stack direction={row} spacing={1}>
        <TextField
          label={t("percent")}
          size="small"
          type="number"
          value={rules.commission}
          onChange={(e) => R({ ...rules, commission: Number(e.target.value) })}
        />
        <Button
          variant="outlined"
          disabled={busy || !Number.isInteger(rules.commission) || rules.commission < 0 || rules.commission > 100}
          onClick={() => void submit("rules", "PUT", rules)}
        >
          {t("save")}
        </Button>
      </Stack>
      <Divider />
      <Stack direction="row" justifyContent="space-between">
        <Typography variant="h6">{t("products")}</Typography>
        <Button variant="contained" onClick={() => P({ ...initial })}>
          {t("newProduct")}
        </Button>
      </Stack>
      {data.products.map((item) => (
        <Stack
          role="group"
          aria-label={item.name}
          key={item.id}
          direction={row}
          justifyContent="space-between"
          spacing={1}
          sx={{ borderBottom: 1, borderColor: "divider", pb: 1 }}
        >
          <div>
            <Typography>{item.name}</Typography>
            <Typography variant="body2" color="text.secondary">
              {t(item.kind)} · {item.kind === "points" ? money(item.price) : item.price + " " + t("unit")} ·{" "}
              {t(item.active ? "active" : "off")}
            </Typography>
          </div>
          <Stack direction="row" flexWrap="wrap">
            <Button onClick={() => P({ ...item })}>{t("edit")}</Button>
            <Button disabled={busy} onClick={() => void submit("voucher", "POST", { product: item.id })}>
              {t("issue")}
            </Button>
          </Stack>
        </Stack>
      ))}
      {!data.products.length && t("empty")}
      <Divider />
      <Stack direction="row" justifyContent="space-between">
        <Typography variant="h6">{t("pending")}</Typography>
        <Button onClick={reload}>{t("refresh")}</Button>
      </Stack>
      {data.pending.map((o) => (
        <Stack direction={row} justifyContent="space-between" key={o.id}>
          <Typography>
            #{o.id} · {o.label} · {money(o.price)}
          </Typography>
          <Button onClick={() => O(o)}>{t("receipt")}</Button>
        </Stack>
      ))}
      {!data.pending.length && t("empty")}
      <Dialog open={!!p} fullWidth maxWidth="xs" onClose={() => !busy && P(undefined)}>
        <DialogTitle>{t(p?.id ? "edit" : "newProduct")}</DialogTitle>
        {p && (
          <DialogContent>
            <Stack spacing={2} sx={{ pt: 1 }}>
              <TextField label={t("name")} value={p.name} onChange={(e) => P({ ...p, name: e.target.value })} />
              <TextField
                select
                label={t("kind")}
                value={p.kind}
                onChange={(e) => {
                  const kind = e.target.value as Product["kind"];
                  P({
                    ...p,
                    kind,
                    days: kind === "points" ? 0 : 30,
                    value: kind === "member" ? data.groups[0]?.id ?? 0 : kind === "points" ? 100 : 10485760,
                  });
                }}
              >
                {(["capacity", "member", "points"] as const).map((k) => (
                  <MenuItem key={k} value={k}>
                    {t(k)}
                  </MenuItem>
                ))}
              </TextField>
              {p.kind === "member" ? (
                <TextField
                  select
                  label={t("group")}
                  value={p.value}
                  onChange={(e) => P({ ...p, value: Number(e.target.value) })}
                >
                  {data.groups.map((g) => (
                    <MenuItem key={g.id} value={g.id}>
                      {g.name} · #{g.id}
                    </MenuItem>
                  ))}
                </TextField>
              ) : (
                <TextField
                  type="number"
                  label={t(p.kind === "points" ? "amount" : "size")}
                  value={p.value / (p.kind === "capacity" ? 1048576 : 1)}
                  onChange={(e) => P({ ...p, value: Number(e.target.value) * (p.kind === "capacity" ? 1048576 : 1) })}
                />
              )}
              <TextField
                type="number"
                label={t(p.kind === "points" ? "cash" : "price")}
                value={p.price / (p.kind === "points" ? 100 : 1)}
                onChange={(e) =>
                  P({ ...p, price: Math.round(Number(e.target.value) * (p.kind === "points" ? 100 : 1)) })
                }
              />
              {p.kind !== "points" && (
                <TextField
                  type="number"
                  label={t("days")}
                  value={p.days}
                  onChange={(e) => P({ ...p, days: Number(e.target.value) })}
                />
              )}
              <FormControlLabel
                label={t("active")}
                control={<Switch checked={p.active} onChange={(_, active) => P({ ...p, active })} />}
              />
            </Stack>
          </DialogContent>
        )}
        <DialogActions>
          <Button disabled={busy} onClick={() => P(undefined)}>
            {t("cancel")}
          </Button>
          <Button
            variant="contained"
            disabled={
              busy ||
              !p?.name.trim() ||
              p.price <= 0 ||
              p.value <= 0 ||
              !Number.isSafeInteger(p.value) ||
              !Number.isInteger(p.days) ||
              p.days > 3650 ||
              (p.kind !== "points" && p.days < 1)
            }
            onClick={() => void submit("product", "PUT", p)}
          >
            {t("save")}
          </Button>
        </DialogActions>
      </Dialog>
      <Dialog open={!!code} onClose={() => C("")} fullWidth maxWidth="xs">
        <DialogTitle>{t("code")}</DialogTitle>
        <DialogContent>
          <Stack spacing={1} sx={{ pt: 1 }}>
            <TextField label={t("code")} value={code} slotProps={{ input: { readOnly: true } }} />
            <Typography variant="body2">{t("copyHint")}</Typography>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => C("")}>{t("confirm")}</Button>
        </DialogActions>
      </Dialog>
      <Dialog open={!!order} onClose={() => !busy && O(undefined)} fullWidth maxWidth="xs">
        <DialogTitle>{t("receipt")}</DialogTitle>
        <DialogContent>
          <Typography>
            #{order?.id} · {money(order?.price ?? 0)}
          </Typography>
          <Alert severity="warning" sx={{ mt: 1 }}>
            {t("receiptHint")}
          </Alert>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => O(undefined)}>
            {t("cancel")}
          </Button>
          <Button
            variant="contained"
            disabled={busy}
            onClick={() => void submit("confirm", "POST", { order: order?.id, amount: order?.price })}
          >
            {t("confirm")}
          </Button>
        </DialogActions>
      </Dialog>
    </Stack>
  );
}
