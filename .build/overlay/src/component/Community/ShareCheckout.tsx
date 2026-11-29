import { useContext, useState } from "react";
import { Alert, Button, Card, CardContent, Stack, Typography } from "@mui/material";
import { useNavigate } from "react-router-dom";
import SessionManager from "../../session";
import CrUri from "../../util/uri";
import { send } from "../../api/request";
import { useAppDispatch, useAppSelector } from "../../redux/hooks";
import { FmIndexContext } from "../FileManager/FmIndexContext";
import { refreshFileList } from "../../redux/thunks/filemanager";
import { useResource, useText } from "./market";
export default function ShareCheckout() {
  const i = useContext(FmIndexContext),
    path = useAppSelector((s) => s.fileManager[i].path),
    dispatch = useAppDispatch(),
    navigate = useNavigate(),
    t = useText(),
    [busy, B] = useState(false);
  const uri = new CrUri(path!);
  const { data, error } = useResource<{ name: string; price: number }>(
    "/share/info/" + encodeURIComponent(uri.id()) + "?" + new URLSearchParams({ password: uri.password() }),
  );
  return (
    <Card variant="outlined" sx={{ maxWidth: 420, width: "100%" }}>
      <CardContent>
        <Stack spacing={2}>
          <Typography variant="overline" color="text.secondary">
            {t("paidLink")}
          </Typography>
          <Typography variant="h6">{data?.name}</Typography>
          {error && <Alert severity="error">{t("fail")}</Alert>}
          {data && (
            <Typography>
              {data.price} {t("unit")}
            </Typography>
          )}
          {SessionManager.currentLoginOrNull() ? (
            <Button
              disabled={!data?.price || busy}
              variant="contained"
              onClick={async () => {
                B(true);
                try {
                  await dispatch(
                    send("/store/share/" + uri.id(), {
                      method: "POST",
                      data: { price: data?.price, password: uri.password() },
                    }),
                  );
                  dispatch(refreshFileList(i));
                } catch {
                  /* Keep the paywall visible; the request layer explains the failure. */
                } finally {
                  B(false);
                }
              }}
            >
              {t("unlock")}
            </Button>
          ) : (
            <Button
              onClick={() => navigate("/session?redirect=" + encodeURIComponent(location.pathname + location.search))}
            >
              {t("signIn")}
            </Button>
          )}
        </Stack>
      </CardContent>
    </Card>
  );
}
