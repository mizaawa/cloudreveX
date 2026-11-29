import {
  Alert,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  IconButton,
  Radio,
  RadioGroup,
  Skeleton,
  Stack,
  Tooltip,
  Typography,
} from "@mui/material";
import EditOutlined from "@mui/icons-material/EditOutlined";
import React, { useContext, useEffect, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { useSnackbar } from "notistack";
import { getFileInfo } from "../../api/api";
import { FileResponse, FileType, Metadata } from "../../api/explorer";
import { send } from "../../api/request";
import { useAppDispatch } from "../../redux/hooks";
import { setSidebar } from "../../redux/globalStateSlice";
import { refreshFileList } from "../../redux/thunks/filemanager";
import CrUri, { Filesystem } from "../../util/uri";
import { FmIndexContext } from "../FileManager/FmIndexContext";

export interface PolicyOption {
  id: number;
  key: string;
  name: string;
  default: boolean;
}
export function canSetFolderPolicy(file?: FileResponse): file is FileResponse {
  return (
    !!file?.owned &&
    file.type === FileType.folder &&
    !file.metadata?.[Metadata.share_redirect] &&
    new CrUri(file.path).fs() === Filesystem.my
  );
}
export function FolderPolicyDialog({ target, onClose }: { target: FileResponse; onClose: () => void }) {
  const dispatch = useAppDispatch(),
    index = useContext(FmIndexContext),
    { t } = useTranslation();
  const { enqueueSnackbar } = useSnackbar();
  const labelId = useId();
  const [options, setOptions] = useState<PolicyOption[]>();
  const [initial, setInitial] = useState<number>(0),
    [value, setValue] = useState<number>(0);
  const [attempt, setAttempt] = useState(0),
    [failed, setFailed] = useState(false),
    [saving, setSaving] = useState(false);
  const inherit = t(new CrUri(target.path).is_root() ? "parity.policyDefault" : "parity.inherit");
  useEffect(() => {
    let current = true;
    setFailed(false);
    setOptions(undefined);
    Promise.all([
      dispatch(send<PolicyOption[]>("/file/policy-options")),
      dispatch(getFileInfo({ uri: target.path, extended: true })),
    ])
      .then(([o, file]) => {
        if (!current) return;
        if (!canSetFolderPolicy(file) || file.id !== target.id || !file.extended_info) {
          setFailed(true);
          return;
        }
        const bound = file.extended_info.storage_policy?.id;
        const id = bound ? o.find((p) => p.key === bound)?.id ?? -1 : 0;
        setOptions(o);
        setInitial(id);
        setValue(id);
      })
      .catch(() => {
        if (current) setFailed(true);
      });
    return () => {
      current = false;
    };
  }, [attempt, dispatch, target.id, target.path]);
  const save = async () => {
    if (!options || saving || value < 0 || value === initial) return;
    setSaving(true);
    try {
      await dispatch(send("/file/mount", { method: "PUT", data: { uri: target.path, policy: value } }));
      dispatch((inner, getState) => {
        const { sidebarOpen, sidebarTarget } = getState().globalState;
        if (sidebarOpen && typeof sidebarTarget === "object" && sidebarTarget.id === target.id) {
          inner(setSidebar({ open: true, target: { ...sidebarTarget } }));
        }
        void inner(refreshFileList(index));
      });
      enqueueSnackbar(t("parity.saved"), { variant: "success" });
      onClose();
    } catch {
      /* request errors are shown by the shared request handler */
    } finally {
      setSaving(false);
    }
  };
  return (
    <Dialog
      open
      onClose={() => {
        if (!saving) onClose();
      }}
      fullWidth
      maxWidth="xs"
      aria-labelledby={labelId}
    >
      <DialogTitle id={labelId}>{t("parity.folderPolicy")}</DialogTitle>
      <DialogContent>
        <Stack gap={1}>
          <Typography variant="subtitle2" sx={{ overflowWrap: "anywhere" }}>
            {target.name || t("navbar.myFiles")}
          </Typography>
          <Typography variant="body2" color="text.secondary">
            {t("parity.policyHelp")}
          </Typography>
          {failed ? (
            <Alert
              severity="error"
              action={<Button onClick={() => setAttempt((n) => n + 1)}>{t("parity.policyRetry")}</Button>}
            >
              {t("parity.policyLoadFailed")}
            </Alert>
          ) : !options ? (
            <Typography role="status" variant="body2">
              {t("parity.loadingPolicy")}
            </Typography>
          ) : (
            <>
              {initial < 0 && <Alert severity="warning">{t("parity.policyUnavailable")}</Alert>}
              <RadioGroup aria-labelledby={labelId} value={value} onChange={(e) => setValue(Number(e.target.value))}>
                <FormControlLabel value={0} control={<Radio size="small" />} disabled={saving} label={inherit} />
                {options.map((p) => (
                  <FormControlLabel
                    sx={{ overflowWrap: "anywhere" }}
                    key={p.id}
                    value={p.id}
                    control={<Radio size="small" />}
                    disabled={saving}
                    label={p.name}
                  />
                ))}
              </RadioGroup>
              <Typography variant="caption" color="text.secondary">
                {t("parity.folderOptionsHint")}
              </Typography>
            </>
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button disabled={saving} onClick={onClose}>
          {t("common:cancel")}
        </Button>
        <Button variant="contained" disabled={!options || initial === value || value < 0 || saving} onClick={save}>
          {t("parity.save")}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
export default function FolderPolicy({ target }: { target: FileResponse }) {
  const { t } = useTranslation(),
    [open, setOpen] = useState(false);
  return (
    <Box>
      <Typography variant="body2" fontWeight={500}>
        {t("parity.folderPolicy")}
      </Typography>
      <Stack direction="row" alignItems="center" justifyContent="space-between">
        {target.extended_info ? (
          <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: "anywhere" }}>
            {target.extended_info.storage_policy?.name ??
              t(new CrUri(target.path).is_root() ? "parity.policyDefault" : "parity.inherit")}
          </Typography>
        ) : (
          <Skeleton width={90} />
        )}
        <Tooltip title={t("parity.editFolderPolicy")}>
          <IconButton size="small" onClick={() => setOpen(true)} aria-label={t("parity.editFolderPolicy")}>
            <EditOutlined sx={{ fontSize: 16 }} />
          </IconButton>
        </Tooltip>
      </Stack>
      {open && <FolderPolicyDialog target={target} onClose={() => setOpen(false)} />}
    </Box>
  );
}
