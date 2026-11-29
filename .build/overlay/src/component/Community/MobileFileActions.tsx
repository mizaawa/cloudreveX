import React, { useContext } from "react";
import { IconButton, useMediaQuery, useTheme } from "@mui/material";
import MoreHorizontal from "../Icons/MoreHorizontal";
import { useTranslation } from "react-i18next";
import { FileResponse } from "../../api/explorer";
import { useAppDispatch } from "../../redux/hooks";
import { openFileContextMenu } from "../../redux/thunks/file";
import { FmIndexContext } from "../FileManager/FmIndexContext";
import { FileManagerIndex } from "../FileManager/FileManager";
export function MobileFileActions({ file, withinButton = false }: { file: FileResponse; withinButton?: boolean }) {
  const index = useContext(FmIndexContext);
  const dispatch = useAppDispatch();
  const { t } = useTranslation();
  const theme = useTheme();
  const compact = useMediaQuery(theme.breakpoints.down("sm"));
  if (!compact || index !== FileManagerIndex.main) return null;
  return (
    <IconButton
      component={withinButton ? "span" : "button"}
      role="button"
      tabIndex={0}
      size="small"
      sx={{ flexShrink: 0, width: 44, height: 44, ml: "auto" }}
      aria-label={t("parity.itemActions", { name: file.name })}
      aria-haspopup="menu"
      onDoubleClick={(e: React.MouseEvent<HTMLElement>) => e.stopPropagation()}
      onClick={(e: React.MouseEvent<HTMLElement>) => dispatch(openFileContextMenu(index, file, true, e, "file", false))}
    >
      <MoreHorizontal fontSize="small" />
    </IconButton>
  );
}
