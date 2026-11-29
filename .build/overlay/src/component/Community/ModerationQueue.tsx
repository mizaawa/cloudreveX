import React, { useState } from "react";
import {
  Accordion,
  AccordionDetails,
  AccordionSummary,
  Alert,
  Box,
  Button,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { useTranslation } from "react-i18next";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
import { useFeed } from "./useFeed";
interface Report {
  id: number;
  reason: string;
  target_kind: string;
  target_id: number;
  reporter_id: number;
  status: string;
  resolution?: string;
}
function Reports() {
  const { t } = useTranslation(),
    dispatch = useAppDispatch(),
    [status, setStatus] = useState("open"),
    [notes, setNotes] = useState<Record<number, string>>({}),
    [busy, setBusy] = useState(false);
  const feed = useFeed<Report>(`/admin/abuse?status=${status}`);
  const review = async (id: number, result: string) => {
    setBusy(true);
    try {
      await dispatch(
        send(`/admin/abuse/${id}`, { method: "PATCH", data: { status: result, resolution: notes[id].trim() } }),
      );
      await feed.refresh();
    } catch {
      /* reported by send */
    } finally {
      setBusy(false);
    }
  };
  return (
    <Stack spacing={2}>
      <TextField select value={status} label={t("parity.status")} onChange={(e) => setStatus(e.target.value)}>
        {["open", "resolved", "dismissed"].map((v) => (
          <MenuItem key={v} value={v}>
            {t(`parity.${v}`)}
          </MenuItem>
        ))}
      </TextField>
      <Button disabled={feed.busy} onClick={feed.refresh}>
        {t("parity.refresh")}
      </Button>
      {feed.failed && <Alert severity="error">{t("parity.loadFailed")}</Alert>}
      {!feed.busy && !feed.failed && !feed.rows.length && <Typography>{t("parity.empty")}</Typography>}
      {feed.rows.map((r) => (
        <Box key={r.id} component="article" sx={{ overflowWrap: "anywhere" }}>
          <Typography variant="subtitle2">
            #{r.id} · {r.target_kind} #{r.target_id}
          </Typography>
          <Typography>{r.reason}</Typography>
          {r.status === "open" ? (
            <>
              <TextField
                size="small"
                fullWidth
                label={t("parity.resolution")}
                value={notes[r.id] ?? ""}
                inputProps={{ maxLength: 2000 }}
                onChange={(e) => setNotes({ ...notes, [r.id]: e.target.value })}
              />
              {["resolved", "dismissed"].map((v) => (
                <Button key={v} disabled={busy || !notes[r.id]?.trim()} onClick={() => review(r.id, v)}>
                  {t(`parity.${v}`)}
                </Button>
              ))}
            </>
          ) : (
            <Typography>{r.resolution}</Typography>
          )}
        </Box>
      ))}
      {feed.more && (
        <Button disabled={feed.busy} onClick={feed.next}>
          {t("parity.more")}
        </Button>
      )}
    </Stack>
  );
}
export default function ModerationQueue() {
  const { t } = useTranslation(),
    [open, setOpen] = useState(false);
  return (
    <Accordion expanded={open} onChange={(_, v) => setOpen(v)}>
      <AccordionSummary>{t("parity.reports")}</AccordionSummary>
      <AccordionDetails>{open && <Reports />}</AccordionDetails>
    </Accordion>
  );
}
