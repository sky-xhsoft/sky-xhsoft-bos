import { defineComponent, h } from 'vue'
import ConfigIcon from './ConfigIcon.vue'

// Adjacent children preserve the R0 menu text contract without template whitespace.
export default defineComponent({
  name: 'MenuLabel',
  props: {
    icon: { type: String, required: true },
    label: { type: String, required: true },
    image: { type: String, default: '' },
  },
  setup(props) {
    return () =>
      h('span', [
        h('span', { class: 'menu-icon' }, [
          h(ConfigIcon, { src: props.image, fallback: props.icon }),
        ]),
        props.label,
      ])
  },
})
