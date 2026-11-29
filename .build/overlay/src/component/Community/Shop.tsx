import RefreshOutlined from "@mui/icons-material/RefreshOutlined";
import { uuidv4 } from "../../util";
import { useState } from "react";
import {
  Alert,
  Box,
  Button,
  Card,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  LinearProgress,
  List,
  ListItem,
  ListItemText,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from "@mui/material";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
import { money, Product, Wallet, useResource, useText } from "./market";
export default function Shop() {
  const t = useText(),
    dispatch = useAppDispatch(),
    { data, error, reload } = useResource<Wallet>("/store");
  const [code, C] = useState(""),
    [confirm, F] = useState<{ p: Product; key: string }>(),
    [busy, B] = useState(false),
    [notice, N] = useState("");
  const run = async (url: string, data: unknown, msg: string) => {
    B(true);
    try {
      await dispatch(send(url, { method: "POST", data }));
      F(undefined);
      if (url === "/store/redeem") C("");
      N(msg);
      reload();
    } catch {
      /* the API displays the error */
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
  if (!data) return <LinearProgress />;
  return (
    <Stack spacing={{ xs: 2, sm: 3 }} sx={{ width: "100%", minWidth: 0 }}>
      {notice && (
        <Alert severity="success" onClose={() => N("")}>
          {notice}
        </Alert>
      )}
      <Card component="section" aria-label={t("store")} variant="outlined" sx={{ px: { xs: 1.5, sm: 2 }, py: 1.25 }}>
        <Stack direction="row" alignItems="center" justifyContent="space-between" gap={1}>
          <Stack direction="row" alignItems="baseline" columnGap={1} flexWrap="wrap">
            <Typography variant="body2" color="text.secondary">
              {t("balance")}
            </Typography>
            <Typography
              component="strong"
              variant="h5"
              fontWeight={650}
              color="primary.main"
              sx={{ fontVariantNumeric: "tabular-nums" }}
            >
              {data.points.toLocaleString()}
            </Typography>
          </Stack>
          <Tooltip title={t("refresh")}>
            <IconButton onClick={reload} aria-label={t("refresh")} sx={{ width: 44, height: 44 }}>
              <RefreshOutlined fontSize="small" />
            </IconButton>
          </Tooltip>
        </Stack>
        <Box
          component="dl"
          sx={{
            m: 0,
            mt: 0.5,
            pt: 1,
            borderTop: 1,
            borderColor: "divider",
            display: "grid",
            gap: 1,
            gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 5.25rem), 1fr))",
          }}
        >
          {[
            [t("currentGroup"), data.group],
            [t("quota"), (data.capacity / 1048576).toLocaleString() + " MiB"],
            ...(data.membership_until ? [[t("expires"), new Date(data.membership_until).toLocaleDateString()]] : []),
          ].map(([label, value]) => (
            <Box key={label} sx={{ minWidth: 0 }}>
              <Typography component="dt" variant="caption" color="text.secondary">
                {label}
              </Typography>
              <Typography component="dd" variant="body2" sx={{ m: 0, fontWeight: 550, overflowWrap: "anywhere" }}>
                {value}
              </Typography>
            </Box>
          ))}
        </Box>
      </Card>
      <Box component="section" aria-label={t("catalog")}>
        <Typography component="h2" variant="subtitle1" fontWeight={600} sx={{ mb: 1 }}>
          {t("catalog")}
        </Typography>
        <Box sx={{ display: "grid", gap: 1, gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 17rem), 1fr))" }}>
          {data.products.map((p) => {
            const details = [
              p.kind === "capacity" ? p.value / 1048576 + " MiB" : p.kind === "points" ? p.value + " " + t("unit") : "",
              p.days ? t("validFor", { count: p.days }) : "",
            ]
              .filter(Boolean)
              .join(" · ");
            return (
              <Card
                component="article"
                aria-label={p.name}
                variant="outlined"
                key={p.id}
                sx={{
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  gap: 1.25,
                  px: 1.5,
                  py: 1.25,
                  minWidth: 0,
                }}
              >
                <Box sx={{ minWidth: 0, overflowWrap: "anywhere" }}>
                  <Typography component="div" variant="caption" color="text.secondary">
                    {t(p.kind)}
                  </Typography>
                  <Typography component="h3" variant="subtitle1" fontWeight={600}>
                    {p.name}
                  </Typography>
                  {details && (
                    <Typography variant="body2" color="text.secondary">
                      {details}
                    </Typography>
                  )}
                </Box>
                <Stack alignItems="flex-end" gap={0.25} sx={{ flex: "0 0 auto", maxWidth: "46%" }}>
                  <Typography variant="body2" fontWeight={600} sx={{ textAlign: "end", overflowWrap: "anywhere" }}>
                    {p.kind === "points" ? money(p.price) : p.price + " " + t("unit")}
                  </Typography>
                  <Button variant="outlined" onClick={() => F({ p, key: uuidv4() })} sx={{ minHeight: 44 }}>
                    {t("buy")}
                  </Button>
                </Stack>
              </Card>
            );
          })}
          {!data.products.length && <Typography color="text.secondary">{t("empty")}</Typography>}
        </Box>
      </Box>
      <Box
        component="form"
        aria-label={t("redeem")}
        onSubmit={(e) => {
          e.preventDefault();
          if (!busy && code.trim().length === 32) void run("/store/redeem", { code: code.trim() }, t("received"));
        }}
        sx={{ display: "flex", gap: 1, alignItems: "center", flexWrap: "wrap" }}
      >
        <TextField
          size="small"
          label={t("code")}
          value={code}
          onChange={(e) => C(e.target.value)}
          sx={{ flex: "1 1 9rem", minWidth: 0, maxWidth: "32rem" }}
        />
        <Button type="submit" variant="outlined" disabled={busy || code.trim().length !== 32} sx={{ minHeight: 44 }}>
          {t("redeem")}
        </Button>
      </Box>
      <Box
        sx={{
          display: "grid",
          gap: 2,
          alignItems: "start",
          gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 20rem), 1fr))",
        }}
      >
        <Box component="section" aria-label={t("orders")} sx={{ minWidth: 0 }}>
          <Typography component="h2" variant="subtitle1" fontWeight={600}>
            {t("orders")}
          </Typography>
          <List dense disablePadding>
            {data.orders.map((o) => (
              <ListItem disableGutters divider key={o.id} sx={{ gap: 1 }}>
                <ListItemText
                  sx={{ overflowWrap: "anywhere" }}
                  primary={o.label}
                  secondary={"#" + o.id + " · " + new Date(o.created_at).toLocaleDateString()}
                />
                <Chip
                  size="small"
                  label={t(o.state)}
                  sx={{
                    maxWidth: "55%",
                    height: "auto",
                    minHeight: 24,
                    "& .MuiChip-label": { whiteSpace: "normal", overflowWrap: "anywhere" },
                  }}
                />
              </ListItem>
            ))}
          </List>
          {!data.orders.length && (
            <Typography variant="body2" color="text.secondary">
              {t("empty")}
            </Typography>
          )}
        </Box>
        <Box component="section" aria-label={t("ledger")} sx={{ minWidth: 0 }}>
          <Typography component="h2" variant="subtitle1" fontWeight={600}>
            {t("ledger")}
          </Typography>
          <List dense disablePadding>
            {data.ledger.map((e) => (
              <ListItem disableGutters divider key={e.id} sx={{ gap: 1 }}>
                <ListItemText primary={t(e.reason)} secondary={"#" + e.order_id} />
                <Typography color={e.delta > 0 ? "success.main" : "text.primary"}>
                  {e.delta > 0 ? "+" : ""}
                  {e.delta}
                </Typography>
              </ListItem>
            ))}
          </List>
          {!data.ledger.length && (
            <Typography variant="body2" color="text.secondary">
              {t("empty")}
            </Typography>
          )}
        </Box>
      </Box>
      <Dialog open={!!confirm} onClose={() => !busy && F(undefined)} fullWidth maxWidth="xs">
        <DialogTitle sx={{ overflowWrap: "anywhere" }}>{confirm?.p.name}</DialogTitle>
        <DialogContent>
          {confirm?.p.kind === "points" ? (
            <>
              {money(confirm.p.price)}
              <Alert severity="info" sx={{ mt: 1 }}>
                {t("topHint")}
              </Alert>
            </>
          ) : (
            confirm?.p.price + " " + t("unit")
          )}
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => F(undefined)}>
            {t("cancel")}
          </Button>
          <Button
            variant="contained"
            disabled={busy || !confirm}
            onClick={() =>
              confirm && void run("/store/buy", { product: confirm.p.id, key: confirm.key }, t("orderPlaced"))
            }
          >
            {t("confirm")}
          </Button>
        </DialogActions>
      </Dialog>
    </Stack>
  );
}
