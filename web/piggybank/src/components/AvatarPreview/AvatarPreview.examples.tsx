import type { Example } from "#internal/examples";
import { Avatar } from "../Avatar/Avatar";
import { AvatarPreview } from "./AvatarPreview";

export const examples: Example[] = [
  {
    name: "Named",
    render: () => (
      <AvatarPreview
        avatar={<Avatar name="Erste Bank" size="large" />}
        name="Erste Bank"
        placeholder="New portfolio"
      />
    ),
  },
  {
    name: "Empty",
    render: () => (
      <AvatarPreview
        avatar={<Avatar icon={null} size="large" />}
        name=""
        placeholder="New portfolio"
      />
    ),
  },
];
