import { cn } from "@/lib/utils";

const sizes = { sm: "size-6", md: "size-7", lg: "size-20 text-2xl" } as const;

/**
 * A user's profile picture, or their initial in a tile when they have none,
 * for the user menu, comment threads and the profile. It is decorative: the
 * username is always written next to it or in a label.
 */
export function Avatar({
  name,
  src,
  size = "md",
  className,
}: {
  name: string;
  /** The user's `avatar_url`, when they have a picture. */
  src?: string;
  size?: keyof typeof sizes;
  className?: string;
}) {
  if (src) {
    return (
      <img
        src={src}
        alt=""
        className={cn("shrink-0 rounded-sm bg-steel-700 object-cover", sizes[size], className)}
      />
    );
  }
  return (
    <span
      aria-hidden="true"
      className={cn(
        "grid shrink-0 select-none place-items-center rounded-sm bg-steel-700 font-mono text-xs uppercase text-steel-50",
        sizes[size],
        className,
      )}
    >
      {name.slice(0, 1)}
    </span>
  );
}
