import React, { useId, useState } from "react";
import {
  Accordion,
  AccordionSummary,
  AccordionDetails,
  Alert,
  Button,
  FormControlLabel,
  Stack,
  Switch,
  Box,
  ButtonBase,
  IconButton,
  Skeleton,
  Tooltip,
  Typography,
} from "@mui/material";
import { useTranslation } from "react-i18next";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
import { useFeed } from "./useFeed";
import ExpandMore from "@mui/icons-material/ExpandMore";
import ArrowSync from "../Icons/ArrowSync";
import TimeBadge from "../Common/TimeBadge";

const descriptions: Record<string, string> = {
  "file.create": "eventCreate",
  "file.modify": "eventModify",
  "file.move": "eventMove",
  "file.rename": "eventRename",
  "file.delete": "eventDelete",
  "user.login": "eventLogin",
};
interface Activity {
  id: number;
  created_at: string;
  action: string;
  actor_id: number;
  file_id?: number;
  address?: string;
}
function FileTimeline({ file }: { file: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(true);
  const contentId = useId();
  const feed = useFeed<Activity>(`/activity?file=${encodeURIComponent(file)}`);
  return (
    <Box
      component="section"
      aria-label={t("parity.fileActivity")}
      sx={{ borderBottom: 1, borderColor: "divider", py: 1 }}
    >
      <Stack direction="row" alignItems="center" justifyContent="space-between">
        <ButtonBase
          onClick={() => setOpen(!open)}
          aria-expanded={open}
          aria-controls={contentId}
          sx={{ gap: 0.5, borderRadius: 1, py: 0.5, color: "text.primary" }}
        >
          <Typography component="span" variant="subtitle1" fontWeight={500}>
            {t("parity.fileActivity")}
          </Typography>
          <ExpandMore sx={{ fontSize: 17, color: "text.secondary", transform: open ? "rotate(180deg)" : undefined }} />
        </ButtonBase>
        {open && (
          <Tooltip title={t("parity.refresh")}>
            <span>
              <IconButton size="small" aria-label={t("parity.refresh")} disabled={feed.busy} onClick={feed.refresh}>
                <ArrowSync fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
        )}
      </Stack>
      <Box id={contentId} hidden={!open} aria-busy={feed.busy}>
        {feed.busy && !feed.rows.length && <Skeleton width="70%" />}
        {feed.failed && (
          <Typography role="alert" color="error" variant="body2">
            {t("parity.loadFailed")}
          </Typography>
        )}
        {!feed.busy && !feed.failed && !feed.rows.length && (
          <Typography color="text.secondary" variant="body2">
            {t("parity.activityEmpty")}
          </Typography>
        )}
        {!!feed.rows.length && (
          <Box component="ol" sx={{ listStyle: "none", pl: 1, my: 0.5, maxHeight: 200, overflow: "auto" }}>
            {feed.rows.map((row) => (
              <Box
                component="li"
                key={row.id}
                sx={{
                  position: "relative",
                  pl: 1.75,
                  py: 0.5,
                  borderLeft: 1,
                  borderColor: "divider",
                  "&::before": {
                    content: "''",
                    position: "absolute",
                    width: 6,
                    height: 6,
                    top: 11,
                    left: -3.5,
                    bgcolor: "text.secondary",
                    borderRadius: "50%",
                  },
                }}
              >
                <Stack
                  direction="row"
                  flexWrap="wrap"
                  alignItems="baseline"
                  justifyContent="space-between"
                  columnGap={1}
                >
                  <Typography variant="body2">{t(`parity.${descriptions[row.action] ?? "eventOther"}`)}</Typography>
                  <TimeBadge datetime={row.created_at} variant="caption" color="text.secondary" />
                </Stack>
              </Box>
            ))}
          </Box>
        )}
        {feed.more && (
          <Button size="small" disabled={feed.busy} onClick={feed.next}>
            {t("parity.more")}
          </Button>
        )}
      </Box>
    </Box>
  );
}
function Entries({ admin }: { admin: boolean }) {
  const { t } = useTranslation(),
    dispatch = useAppDispatch(),
    [archived, setArchived] = useState(false),
    [working, setWorking] = useState(false),
    [confirm, setConfirm] = useState<number>();
  const feed = useFeed<Activity>(admin ? `/admin/activity?archived=${archived}` : "/activity");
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
            {new Date(row.created_at).toLocaleString()} {" · "}
            {admin ? row.action : t(`parity.${descriptions[row.action] ?? "eventOther"}`)}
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
  if (file) return <FileTimeline key={file} file={file} />;
  return (
    <Accordion expanded={open} onChange={(_, v) => setOpen(v)}>
      <AccordionSummary>{t(admin ? "parity.audit" : "parity.myActivity")}</AccordionSummary>
      <AccordionDetails>{open && <Entries admin={admin} />}</AccordionDetails>
    </Accordion>
  );
}
