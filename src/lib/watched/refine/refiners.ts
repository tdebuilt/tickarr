import { Sorts } from "@/types";
import { t } from "@/lib/i18n";

/**
 * Sort data name to user readable value.
 */
export function sortToReadable(n: Sorts) {
	switch (n) {
		case Sorts.DateAdded:
			return t("nav.dateAdded");
		case Sorts.LastChanged:
			return t("nav.lastChanged");
		case Sorts.LastFinished:
			return t("nav.lastFinished");
		case Sorts.Rating:
			return t("nav.rating");
		case Sorts.Alphabetical:
			return t("nav.alphabetical");
		case Sorts.DateReleased:
			return t("nav.releaseDate");
	}
}
