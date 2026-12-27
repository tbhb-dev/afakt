// Planted: two files of one target import each other.
import { second } from './second'

export const first = () => second
