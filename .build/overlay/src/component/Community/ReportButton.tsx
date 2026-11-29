import React, { useState } from "react";
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, TextField } from "@mui/material";
import { useTranslation } from "react-i18next";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
import SessionManager from "../../session";

export default function ReportButton({ kind, target }: { kind: "share" | "user"; target: string }) {
  const { t } = useTranslation();
  const dispatch = useAppDispatch();
  const [open, setOpen] = useState(false),
    [reason, setReason] = useState(""),
    [busy, setBusy] = useState(false),
    [received, setReceived] = useState<number>();
  if (!SessionManager.currentLoginOrNull()) return null;
  const submit = async () => {
    setBusy(true);
    try {
      const receipt = await dispatch(
        send<{ id: number }>("/abuse", { method: "POST", data: { kind, target, reason: reason.trim() } }),
      );
      setReceived(receipt.id);
      setReason("");
    } catch {
      /* send displays the server error */
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button
        size="small"
        onClick={() => {
          setReceived(undefined);
          setOpen(true);
        }}
      >
        {t("parity.report")}
      </Button>
      <Dialog open={open} onClose={() => !busy && setOpen(false)} fullWidth maxWidth="sm">
        <DialogTitle>{t("parity.report")}</DialogTitle>
        <DialogContent>
          {received ? (
            <Alert severity="success">{t("parity.receipt", { id: received })}</Alert>
          ) : (
            <TextField
              autoFocus
              margin="dense"
              label={t("parity.reason")}
              multiline
              fullWidth
              inputProps={{ maxLength: 2000 }}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          )}
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setOpen(false)}>
            {t("parity.close")}
          </Button>
          {!received && (
            <Button disabled={busy || !reason.trim()} onClick={submit}>
              {t("parity.submit")}
            </Button>
          )}
        </DialogActions>
      </Dialog>
    </>
  );
}
