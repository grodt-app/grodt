import {
  Form,
  FormAlert,
  Group,
  GroupRow,
  List,
  PageHeader,
  SearchField,
  Section,
  Sheet,
  SheetPage,
  Submit,
  Text,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api";
import type {
  PluginDirectory,
  PluginReleases,
  PluginRepoRequest,
} from "../../api.gen";
import { formErrors } from "../../formErrors";
import { t } from "../../messages";
import { navigate } from "../../router";
import { underPlugins } from "../../trails";
import {
  directorySections,
  groupIcon,
  groupTitle,
  listingPath,
  rememberToken,
} from "./directory";
import { usePluginList } from "./list";

/**
 * Adds a plugin: the plugins on GitHub in groups with a search, each opening its own page, and
 * for one that is not listed, its GitHub address.
 */
export function AddPluginScreen() {
  const [query, setQuery] = useState("");
  const [addressOpen, setAddressOpen] = useState(false);
  const [repo, setRepo] = useState("");
  const [token, setToken] = useState("");
  const [needsToken, setNeedsToken] = useState(false);
  const { items: plugins } = usePluginList();
  const directory = useQuery({
    queryKey: ["plugin-directory"],
    queryFn: () => api<PluginDirectory>("GET", "/api/v1/plugin-directory"),
    staleTime: 5 * 60_000,
  });
  const find = useMutation({
    mutationFn: () => {
      const body: PluginRepoRequest = { repo, token };
      return api<PluginReleases>(
        "POST",
        "/api/v1/plugin-installs/releases",
        body,
      );
    },
    onError: (error) => {
      if (
        token === "" &&
        formErrors(error, { repo: "server", token: "server" }).field("repo")
      )
        setNeedsToken(true);
    },
    onSuccess: (found) => {
      rememberToken(found.repo, token);
      setAddressOpen(false);
      navigate(listingPath(found.repo));
    },
  });
  const findErrors = formErrors(find.error, {
    repo: "server",
    token: "server",
  });
  const sections = directory.data
    ? directorySections(directory.data.items, query, plugins)
    : [];
  const openAddress = () => {
    setRepo("");
    setToken("");
    setNeedsToken(false);
    find.reset();
    setAddressOpen(true);
  };
  return (
    <>
      <PageHeader trail={underPlugins()} title={t("plugins.add.title")} />
      <SearchField
        label={t("plugins.add.search")}
        placeholder={t("plugins.add.search")}
        value={query}
        onChange={setQuery}
      />
      {directory.isPending || directory.isError ? (
        <Section
          title={t("plugins.add.listed")}
          state={directory.isPending ? "loading" : "error"}
          errorLine={t("section.error")}
          onRetry={() => directory.refetch()}
        />
      ) : directory.data.items.length === 0 ? (
        <Text tone="muted">{t("plugins.add.empty")}</Text>
      ) : sections.length === 0 ? (
        <Text tone="muted">
          {t("plugins.add.noMatch", { query: query.trim() })}
        </Text>
      ) : (
        sections.map((section) => (
          <Section key={section.group} title={t(groupTitle(section.group))}>
            <List
              items={section.rows.map(({ listing, installedId }) => {
                const owner = listing.repo.split("/")[0];
                return {
                  id: listing.repo,
                  avatar: <Tile icon={groupIcon(section.group)} />,
                  title: listing.name,
                  detail:
                    listing.description === ""
                      ? owner
                      : t("plugins.add.rowDetail", {
                          owner,
                          description: listing.description,
                        }),
                  value: installedId ? (
                    <Text tone="muted">{t("plugins.installed")}</Text>
                  ) : undefined,
                  to: installedId
                    ? `/settings/plugins/${encodeURIComponent(installedId)}`
                    : listingPath(listing.repo),
                };
              })}
            />
          </Section>
        ))
      )}
      <Section title={t("plugins.add.notListed")}>
        <List
          items={[
            {
              id: "address",
              avatar: <Tile icon="puzzle" />,
              title: t("plugins.add.address"),
              detail: t("plugins.add.address.detail"),
              onPress: openAddress,
            },
          ]}
        />
      </Section>
      <Text tone="muted">{t("plugins.add.trust")}</Text>
      <Sheet
        title={t("plugins.add.address")}
        open={addressOpen}
        onClose={() => setAddressOpen(false)}
      >
        <SheetPage>
          <Form focusFirst error={find.error} onSubmit={() => find.mutate()}>
            <Group
              note={t(
                needsToken
                  ? "plugins.install.token.hint"
                  : "plugins.install.repo.hint",
              )}
            >
              <GroupRow
                label={t("plugins.add.repo")}
                error={findErrors.field("repo")}
                input={{
                  name: "repo",
                  value: repo,
                  onChange: (value) => {
                    setRepo(value);
                    setToken("");
                    setNeedsToken(false);
                    find.reset();
                  },
                  placeholder: "owner/repo",
                  autoComplete: "off",
                  required: true,
                }}
              />
              {needsToken && (
                <GroupRow
                  label={t("plugins.add.token")}
                  error={findErrors.field("token")}
                  input={{
                    name: "token",
                    type: "password",
                    value: token,
                    onChange: setToken,
                    autoComplete: "new-password",
                  }}
                />
              )}
            </Group>
            <FormAlert message={findErrors.alert} />
            <Submit pending={find.isPending}>{t("plugins.add.find")}</Submit>
          </Form>
        </SheetPage>
      </Sheet>
    </>
  );
}
