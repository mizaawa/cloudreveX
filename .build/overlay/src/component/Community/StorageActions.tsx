import CheckOutlined from "@mui/icons-material/CheckOutlined";
import StorageOutlined from "../Icons/StorageOutlined";
import {
  Alert,
  Button,
  Checkbox,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  LinearProgress,
  ListItemIcon,
  ListItemText,
  Radio,
  RadioGroup,
  Stack,
  Tooltip,
  Typography,
} from "@mui/material";
import React, { useContext, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useSnackbar } from "notistack";
import { Link } from "react-router-dom";
import { FileResponse, FileType, Metadata } from "../../api/explorer";
import { send } from "../../api/request";
import { getTasksPhaseProgress } from "../../api/api";
import { RelocateWorkflowService, TaskResponse, TaskStatus } from "../../api/workflow";
import { useAppDispatch, useAppSelector } from "../../redux/hooks";
import { refreshFileList } from "../../redux/thunks/filemanager";
import { setSidebar } from "../../redux/globalStateSlice";
import CrUri, { Filesystem } from "../../util/uri";
import { FmIndexContext } from "../FileManager/FmIndexContext";
import { FileManagerIndex } from "../FileManager/FileManager";
import { SquareMenu, SquareMenuItem } from "../FileManager/ContextMenu/ContextMenu";
import { ActionButton } from "../FileManager/TopBar/TopActions";
import { canSetFolderPolicy, PolicyOption } from "./FolderPolicy";

function usePolicyOptions(active: boolean, identity: string) {
  const dispatch = useAppDispatch();
  const [options, setOptions] = useState<PolicyOption[]>();
  const [failed, setFailed] = useState(false);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    let live = true;
    setOptions(undefined);
    setFailed(false);
    if (active)
      dispatch(send<PolicyOption[]>("/file/policy-options"))
        .then((o) => {
          if (live) setOptions(o);
        })
        .catch(() => {
          if (live) setFailed(true);
        });
    return () => {
      live = false;
    };
  }, [active, identity, dispatch, attempt]);
  return { options, failed, retry: () => retry((n) => n + 1) };
}
export function canRelocate(f?: FileResponse): f is FileResponse {
  if (!f?.owned || f.metadata?.[Metadata.share_redirect]) return false;
  const uri = new CrUri(f.path);
  return uri.fs() === Filesystem.my && !uri.is_root();
}
export function QuickFolderPolicy() {
  const index = useContext(FmIndexContext);
  const folder = useAppSelector((s) => {
    const f = s.fileManager[index];
    return !f.loading && !f.showError && !f.search_params && !f.list?.single_file_view ? f.list?.parent : undefined;
  });
  const effective = useAppSelector((s) => s.fileManager[index].list?.storage_policy?.id);
  if (index !== FileManagerIndex.main || !canSetFolderPolicy(folder) || !canRelocate(folder)) return null;
  return <FolderSwitch key={folder.path} target={folder} effective={effective} />;
}
function FolderSwitch({ target, effective }: { target: FileResponse; effective?: string }) {
  const { t } = useTranslation();
  const dispatch = useAppDispatch();
  const index = useContext(FmIndexContext);
  const { enqueueSnackbar } = useSnackbar();
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [saving, setSaving] = useState(false);
  const { options, failed, retry } = usePolicyOptions(!!anchor, target.path);
  const change = async (p: PolicyOption) => {
    if (saving) return;
    if (p.key === effective) {
      setAnchor(null);
      return;
    }
    setSaving(true);
    try {
      await dispatch(send("/file/mount", { method: "PUT", data: { uri: target.path, policy: p.id } }));
      setAnchor(null);
      dispatch((inner, getState) => {
        const { sidebarOpen, sidebarTarget } = getState().globalState;
        if (sidebarOpen && typeof sidebarTarget === "object" && sidebarTarget.id === target.id)
          inner(setSidebar({ open: true, target: { ...sidebarTarget } }));
        void inner(refreshFileList(index));
      });
      enqueueSnackbar(t("parity.saved"), { variant: "success" });
    } catch {
      /* shared request handler */
    } finally {
      setSaving(false);
    }
  };
  return (
    <>
      <Tooltip title={t("parity.quickPolicy")}>
        <ActionButton
          aria-label={t("parity.quickPolicy")}
          aria-haspopup="menu"
          aria-expanded={!!anchor}
          onClick={(e) => setAnchor(e.currentTarget)}
          sx={{ minWidth: { xs: 44, sm: 40 }, minHeight: { xs: 44, sm: 0 }, px: { xs: 0, sm: 1.5 } }}
        >
          <StorageOutlined fontSize="small" />
        </ActionButton>
      </Tooltip>
      <SquareMenu
        open={!!anchor}
        anchorEl={anchor}
        onClose={() => {
          if (!saving) setAnchor(null);
        }}
        MenuListProps={{ dense: true, "aria-label": t("parity.quickPolicy") }}
        anchorOrigin={{ vertical: "bottom", horizontal: "right" }}
        transformOrigin={{ vertical: "top", horizontal: "right" }}
      >
        {failed ? (
          <SquareMenuItem onClick={retry}>{t("parity.policyRetry")}</SquareMenuItem>
        ) : !options ? (
          <SquareMenuItem disabled>{t("parity.loadingPolicy")}</SquareMenuItem>
        ) : (
          options.map((p) => (
            <SquareMenuItem
              role="menuitemradio"
              key={p.id}
              aria-checked={p.key === effective}
              disabled={saving}
              sx={{ minHeight: { xs: 44, sm: 32 } }}
              onClick={() => void change(p)}
              sx={{ minHeight: { xs: 44, sm: 36 } }}
            >
              <ListItemIcon>{p.key === effective && <CheckOutlined fontSize="small" />}</ListItemIcon>
              <ListItemText sx={{ overflowWrap: "anywhere" }}>{p.name}</ListItemText>
            </SquareMenuItem>
          ))
        )}
      </SquareMenu>
    </>
  );
}
export function RelocateDialog({ targets, onClose }: { targets: FileResponse[]; onClose: () => void }) {
  const { t } = useTranslation();
  const dispatch = useAppDispatch();
  const { enqueueSnackbar } = useSnackbar();
  const label = useId();
  const { options, failed, retry } = usePolicyOptions(true, targets.map((f) => f.id).join(","));
  const [policy, setPolicy] = useState("");
  const [bind, setBind] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const busy = useRef(false);
  const hasFolder = targets.some((f) => f.type === FileType.folder);
  const submit = async () => {
    if (busy.current || !policy) return;
    busy.current = true;
    setSubmitting(true);
    try {
      const data: RelocateWorkflowService = {
        src: targets.map((f) => f.path),
        dst_policy_id: policy,
        bind_folders: hasFolder && bind,
      };
      await dispatch(send<Pick<TaskResponse, "id">>("/workflow/relocate", { method: "POST", data }));
      enqueueSnackbar(t("parity.relocateQueued"), {
        variant: "success",
        action: (
          <Button component={Link} to="/tasks" color="inherit" size="small">
            {t("parity.viewTasks")}
          </Button>
        ),
      });
      onClose();
    } catch {
      /* request errors are surfaced by send */
    } finally {
      busy.current = false;
      setSubmitting(false);
    }
  };
  return (
    <Dialog
      open
      fullWidth
      maxWidth="xs"
      aria-labelledby={label}
      onClose={() => {
        if (!busy.current) onClose();
      }}
    >
      <DialogTitle id={label}>{t("parity.relocate")}</DialogTitle>
      <DialogContent>
        <Stack gap={1.5}>
          <Typography variant="subtitle2" sx={{ overflowWrap: "anywhere" }}>
            {targets.length === 1 ? targets[0].name : t("parity.selectedTargets", { count: targets.length })}
          </Typography>
          <Typography variant="body2" color="text.secondary">
            {t("parity.relocateHelp")}
          </Typography>
          {failed ? (
            <Alert severity="error" action={<Button onClick={retry}>{t("parity.policyRetry")}</Button>}>
              {t("parity.policyLoadFailed")}
            </Alert>
          ) : !options ? (
            <LinearProgress aria-label={t("parity.loadingPolicy")} />
          ) : (
            <>
              <Typography variant="subtitle2">{t("parity.destinationPolicy")}</Typography>
              <RadioGroup
                aria-label={t("parity.destinationPolicy")}
                value={policy}
                onChange={(e) => setPolicy(e.target.value)}
              >
                {options.map((p) => (
                  <FormControlLabel
                    key={p.id}
                    value={p.key}
                    control={<Radio size="small" />}
                    disabled={submitting}
                    label={p.name}
                  />
                ))}
              </RadioGroup>
            </>
          )}
          {hasFolder && (
            <FormControlLabel
              control={<Checkbox checked={bind} onChange={(e) => setBind(e.target.checked)} disabled={submitting} />}
              label={t("parity.relocationBinding")}
            />
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button disabled={submitting} onClick={onClose}>
          {t("common:cancel")}
        </Button>
        <Button variant="contained" disabled={submitting || !policy} onClick={() => void submit()}>
          {t("parity.queueMigration")}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
export function RelocateProgress({ task }: { task: TaskResponse }) {
  const dispatch = useAppDispatch();
  const { t } = useTranslation();
  const [live, setLive] = useState<{ current: number; total: number }>();
  useEffect(() => {
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    const tick = async () => {
      try {
        const p = (await dispatch(getTasksPhaseProgress(task.id))).relocate;
        if (active && p) setLive(p);
      } catch {
        /* retain last confirmed progress */
      } finally {
        if (active) timer = setTimeout(tick, 2500);
      }
    };
    if (task.status === TaskStatus.processing || task.status === TaskStatus.queued) void tick();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [dispatch, task.id, task.status]);
  const running = task.status === TaskStatus.processing || task.status === TaskStatus.queued;
  const current = (running && live ? live.current : task.summary?.props.done) ?? 0;
  const total = (running && live ? live.total : task.summary?.props.total) ?? 0;
  return (
    <Stack spacing={0.5}>
      <Typography variant="body2" color="text.secondary">
        {t("parity.migrationProgress", { current, total })}
      </Typography>
      {running && (
        <LinearProgress
          aria-label={t("parity.relocate")}
          variant={total ? "determinate" : "indeterminate"}
          value={total ? (100 * current) / total : 0}
        />
      )}
    </Stack>
  );
}
