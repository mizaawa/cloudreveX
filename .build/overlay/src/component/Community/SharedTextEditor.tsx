import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  LinearProgress,
  TextField,
} from "@mui/material";
import { FileResponse, FileType, NavigatorCapability } from "../../api/explorer";
import { sendUpdateFile } from "../../api/api";
import { useAppDispatch } from "../../redux/hooks";
import { getEntityContent } from "../../redux/thunks/file";
import { refreshFileList } from "../../redux/thunks/filemanager";
import Boolset from "../../util/boolset";
import CrUri, { Filesystem } from "../../util/uri";
import { useText } from "./market";

// A lightweight, on-site UTF-8 editor for shared notes; no external viewer/CDN.
export function canEditSharedText(file: FileResponse) {
  const caps = new Boolset(file.capability);
  return (
    new CrUri(file.path).fs() === Filesystem.share &&
    file.type === FileType.file &&
    file.size <= 1024 * 1024 &&
    /\.(txt|md|csv|json|yaml|yml|log)$/i.test(file.name) &&
    caps.enabled(NavigatorCapability.download_file) &&
    caps.enabled(NavigatorCapability.rename_file)
  );
}
export function SharedTextEditor({ file, index, close }: { file: FileResponse; index: number; close: () => void }) {
  const dispatch = useAppDispatch(),
    t = useText();
  const [original, setOriginal] = useState<string>(),
    [text, setText] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  useEffect(() => {
    let active = true;
    dispatch(getEntityContent(file, file.primary_entity))
      .then((bytes) => {
        const value = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(bytes);
        if (active) {
          setOriginal(value);
          setText(value);
        }
      })
      .catch(() => {
        if (active) setError(t("textLoadFailed"));
      });
    return () => {
      active = false;
    };
  }, [dispatch, file]);
  async function save() {
    setBusy(true);
    setError("");
    try {
      await dispatch(sendUpdateFile({ uri: file.path, previous: file.primary_entity }, text));
      dispatch(refreshFileList(index));
      close();
    } catch (e) {
      setError(e instanceof Error ? e.message : t("fail"));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      open
      fullWidth
      maxWidth="sm"
      onClose={() => {
        if (!busy) close();
      }}
    >
      <DialogTitle>{file.name}</DialogTitle>
      <DialogContent>
        {error && <Alert severity="error">{error}</Alert>}
        {original === undefined ? (
          !error && <LinearProgress />
        ) : (
          <TextField
            sx={{ mt: 1 }}
            label={t("textContents")}
            multiline
            minRows={6}
            maxRows={16}
            fullWidth
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
        )}
      </DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={close}>
          {t("cancel")}
        </Button>
        <Button variant="contained" disabled={busy || original === undefined || original === text} onClick={save}>
          {t("save")}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
