import React, { useState } from "react";
import {
  Accordion,
  AccordionSummary,
  AccordionDetails,
  Alert,
  Button,
  FormControlLabel,
  Stack,
  Switch,
  Typography,
} from "@mui/material";
import { useTranslation } from "react-i18next";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
import { useFeed } from "./useFeed";
interface Activity {
  id: number;
  created_at: string;
  action: string;
  actor_id: number;
  file_id?: number;
  address?: string;
}
function Entries({ admin, file }: { admin: boolean; file?: string }) {
  const { t } = useTranslation(),
    dispatch = useAppDispatch(),
    [archived, setArchived] = useState(false),
    [working, setWorking] = useState(false),
    [confirm, setConfirm] = useState<number>();
  const feed = useFeed<Activity>(
    admin ? `/admin/activity?archived=${archived}` : `/activity${file ? "?file=" + encodeURIComponent(file) : ""}`,
  );
  const change = async (id: number) => {
    setWorking(true);
    try {
      await dispatch(
        send("/admin/activity", { method: "PATCH", data: { action: archived ? "delete" : "archive", ids: [id] } }),
      );
      await feed.refresh();
      setConfirm(undefined);
    } catch {
      /* reported by send */
    } finally {
      setWorking(false);
    }
  };
  return (
    <Stack gap={1}>
      {admin && (
        <FormControlLabel
          control={
            <Switch
              checked={archived}
              onChange={(e) => {
                setArchived(e.target.checked);
                setConfirm(undefined);
              }}
            />
          }
          label={t("parity.archived")}
        />
      )}
      <Button disabled={feed.busy} onClick={feed.refresh}>
        {t("parity.refresh")}
      </Button>
      {feed.failed && <Alert severity="error">{t("parity.loadFailed")}</Alert>}
      {!feed.busy && !feed.failed && !feed.rows.length && <Typography>{t("parity.empty")}</Typography>}
      {feed.rows.map((row) => (
        <Stack key={row.id} direction="row" flexWrap="wrap" alignItems="center" gap={1}>
          <Typography>
            {new Date(row.created_at).toLocaleString()} · {row.action}
          </Typography>
          {admin && (
            <>
              <Typography variant="caption">
                {t("parity.actor", { id: row.actor_id })} {row.address}
              </Typography>
              <Button
                size="small"
                disabled={working}
                onClick={() => (archived && confirm !== row.id ? setConfirm(row.id) : change(row.id))}
              >
                {t(!archived ? "parity.archive" : confirm === row.id ? "parity.confirmDelete" : "parity.delete")}
              </Button>
            </>
          )}
        </Stack>
      ))}
      {feed.more && (
        <Button disabled={feed.busy} onClick={feed.next}>
          {t("parity.more")}
        </Button>
      )}
    </Stack>
  );
}
export default function ActivityFeed({ admin = false, file }: { admin?: boolean; file?: string }) {
  const { t } = useTranslation(),
    [open, setOpen] = useState(false);
  return (
    <Accordion expanded={open} onChange={(_, v) => setOpen(v)}>
      <AccordionSummary>
        {t(file ? "parity.fileActivity" : admin ? "parity.audit" : "parity.myActivity")}
      </AccordionSummary>
      <AccordionDetails>{open && <Entries admin={admin} file={file} />}</AccordionDetails>
    </Accordion>
  );
}
