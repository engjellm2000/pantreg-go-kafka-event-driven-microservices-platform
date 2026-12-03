import { Baby, BookOpen, Coffee, Dumbbell, LayoutGrid, Shirt, Smartphone, Sofa, Sparkles, type IconComponent } from "@/components/icons";

const icons: Record<string, IconComponent> = {
  "Teknologji": Smartphone,
  "Bukuri & kujdes": Sparkles,
  "Modë": Shirt,
  "Shtëpi & kuzhinë": Sofa,
  "Sport & outdoor": Dumbbell,
  "Fëmijë & bebe": Baby,
  "Libra & zyra": BookOpen,
  "Ushqim & pije": Coffee,
};

export function departmentIcon(name: string): IconComponent {
  return icons[name] ?? LayoutGrid;
}
