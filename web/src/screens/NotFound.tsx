import { Link, PageHeader, Stack, Text } from "@grodt/piggybank";
import { t } from "../messages";

export function NotFound() {
  return (
    <>
      <PageHeader title={t("notFound.title")} />
      <Stack gap="md">
        <Text>{t("notFound.line")}</Text>
        <Text>
          <Link to="/">{t("notFound.back")}</Link>
        </Text>
      </Stack>
    </>
  );
}
