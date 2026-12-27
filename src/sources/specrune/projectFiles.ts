/** 宿主为一次只读投影限定的文件读取面。不可用的文件没有大小，读取时抛错。 */
export interface ProjectFiles {
  readText(path: string, encoding: 'utf8'): Promise<string>
  size(path: string): number | undefined
}
