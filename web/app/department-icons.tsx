import { Baby, BookOpen, Coffee, Dumbbell, LayoutGrid, Shirt, Smartphone, Sofa, Sparkles, type LucideIcon } from "lucide-react";

const icons: Record<string, LucideIcon> = {
  "Teknologji": Smartphone,
  "Bukuri & kujdes": Sparkles,
  "Modë": Shirt,
  "Shtëpi & kuzhinë": Sofa,
  "Sport & outdoor": Dumbbell,
  "Fëmijë & bebe": Baby,
  "Libra & zyra": BookOpen,
  "Ushqim & pije": Coffee,
};

export function departmentIcon(name: string): LucideIcon {
  return icons[name] ?? LayoutGrid;
}
